package connector

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// PostgresCredentials is the config blob for a "postgres" connection.
// Either provide a full URL/DSN, or the discrete host/port/user/... fields.
type PostgresCredentials struct {
	URL      string `json:"url"`      // e.g. postgres://user:pass@host:5432/db?sslmode=disable
	DSN      string `json:"dsn"`      // alias for URL
	Host     string `json:"host"`
	Port     string `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	DBName   string `json:"dbname"`
	SSLMode  string `json:"sslmode"`
}

func (c PostgresCredentials) dsn() string {
	if c.URL != "" {
		return c.URL
	}
	if c.DSN != "" {
		return c.DSN
	}
	port := c.Port
	if port == "" {
		port = "5432"
	}
	ssl := c.SSLMode
	if ssl == "" {
		ssl = "disable"
	}
	return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=%s",
		c.User, c.Password, c.Host, port, c.DBName, ssl)
}

// PostgresConnector implements Connector, MetadataConnector, SourceConnector and GoldConnector.
type PostgresConnector struct{}

func (p *PostgresConnector) parse(creds json.RawMessage) (PostgresCredentials, error) {
	var c PostgresCredentials
	if err := json.Unmarshal(creds, &c); err != nil {
		return c, apperrors.NewValidationError("postgres: invalid config: " + err.Error())
	}
	if c.URL == "" && c.DSN == "" && (c.Host == "" || c.User == "" || c.DBName == "") {
		return c, apperrors.NewValidationError("postgres: provide a url/dsn, or host, user and dbname")
	}
	return c, nil
}

func (p *PostgresConnector) connect(ctx context.Context, creds json.RawMessage) (*pgx.Conn, error) {
	c, err := p.parse(creds)
	if err != nil {
		return nil, err
	}
	conn, err := pgx.Connect(ctx, c.dsn())
	if err != nil {
		return nil, apperrors.NewInternalError("postgres: failed to connect", err)
	}
	return conn, nil
}

func (p *PostgresConnector) Test(ctx context.Context, creds json.RawMessage) error {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	if err := conn.Ping(ctx); err != nil {
		return apperrors.NewInternalError("postgres: ping failed", err)
	}
	return nil
}

func (p *PostgresConnector) ListTables(ctx context.Context, creds json.RawMessage) ([]TableRef, error) {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)

	rows, err := conn.Query(ctx, `
		SELECT table_schema, table_name
		FROM information_schema.tables
		WHERE table_type IN ('BASE TABLE', 'VIEW')
		  AND table_schema NOT IN ('pg_catalog', 'information_schema')
		ORDER BY table_schema, table_name`)
	if err != nil {
		return nil, apperrors.NewInternalError("postgres: list tables failed", err)
	}
	defer rows.Close()

	var out []TableRef
	for rows.Next() {
		var t TableRef
		if err := rows.Scan(&t.Schema, &t.Name); err != nil {
			return nil, apperrors.NewInternalError("postgres: scan table failed", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (p *PostgresConnector) GetSchema(ctx context.Context, creds json.RawMessage, t TableRef) ([]ColumnInfo, error) {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)

	schema := t.Schema
	if schema == "" {
		schema = "public"
	}
	rows, err := conn.Query(ctx, `
		SELECT column_name, data_type
		FROM information_schema.columns
		WHERE table_schema = $1 AND table_name = $2
		ORDER BY ordinal_position`, schema, t.Name)
	if err != nil {
		return nil, apperrors.NewInternalError("postgres: get schema failed", err)
	}
	defer rows.Close()

	var out []ColumnInfo
	for rows.Next() {
		var ci ColumnInfo
		if err := rows.Scan(&ci.Name, &ci.DataType); err != nil {
			return nil, apperrors.NewInternalError("postgres: scan column failed", err)
		}
		out = append(out, ci)
	}
	return out, rows.Err()
}

func (p *PostgresConnector) Preview(ctx context.Context, creds json.RawMessage, t TableRef, limit int) ([]Row, error) {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	if limit <= 0 {
		limit = 10
	}
	q := fmt.Sprintf("SELECT * FROM %s LIMIT %d", qualify(t), limit)
	return queryRows(ctx, conn, q)
}

func (p *PostgresConnector) Extract(ctx context.Context, creds json.RawMessage, t TableRef, columns []string) ([]Row, error) {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)

	colExpr := "*"
	if len(columns) > 0 {
		quoted := make([]string, len(columns))
		for i, c := range columns {
			quoted[i] = pgx.Identifier{c}.Sanitize()
		}
		colExpr = strings.Join(quoted, ", ")
	}
	q := fmt.Sprintf("SELECT %s FROM %s", colExpr, qualify(t))
	return queryRows(ctx, conn, q)
}

// ExtractJoined runs a base table LEFT JOINed along the given FK steps, grouped
// by the identity column, aggregating every other projected column into a
// distinct comma-separated list — one row per identity, to-many safe.
func (p *PostgresConnector) ExtractJoined(ctx context.Context, creds json.RawMessage,
	baseSchema, baseTable, identityColumn, identityAlias string,
	joins []JoinStep, cols []ProjectedColumn) ([]Row, error) {

	conn, err := p.connect(ctx, creds)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)

	qtbl := func(schema, table string) string {
		if schema != "" {
			return pgx.Identifier{schema, table}.Sanitize()
		}
		return pgx.Identifier{table}.Sanitize()
	}
	id := func(s string) string { return pgx.Identifier{s}.Sanitize() }

	// Assign a safe alias to each distinct schema.table; base = "b".
	alias := map[string]string{}
	key := func(s, t string) string { return s + "\x00" + t }
	alias[key(baseSchema, baseTable)] = "b"

	var from strings.Builder
	from.WriteString(fmt.Sprintf("%s AS b", qtbl(baseSchema, baseTable)))
	n := 0
	for _, j := range joins {
		k := key(j.ToSchema, j.ToTable)
		if _, ok := alias[k]; !ok {
			n++
			alias[k] = fmt.Sprintf("j%d", n)
		}
		fromAlias := alias[key(j.FromSchema, j.FromTable)]
		toAlias := alias[k]
		from.WriteString(fmt.Sprintf("\nLEFT JOIN %s AS %s ON %s.%s = %s.%s",
			qtbl(j.ToSchema, j.ToTable), toAlias,
			fromAlias, id(j.FromColumn), toAlias, id(j.ToColumn)))
	}

	sel := []string{fmt.Sprintf("b.%s AS %s", id(identityColumn), id(identityAlias))}
	for _, c := range cols {
		a := alias[key(c.Schema, c.Table)]
		if a == "" {
			a = "b" // column lives on the base table
		}
		expr := fmt.Sprintf("(%s.%s)::text", a, id(c.Column))
		sel = append(sel, fmt.Sprintf("string_agg(DISTINCT %s, ', ' ORDER BY %s) AS %s", expr, expr, id(c.Alias)))
	}

	q := fmt.Sprintf("SELECT %s\nFROM %s\nWHERE b.%s IS NOT NULL\nGROUP BY b.%s",
		strings.Join(sel, ", "), from.String(), id(identityColumn), id(identityColumn))
	return queryRows(ctx, conn, q)
}

// EnsureTable creates the gold schema+table if absent, then adds any columns
// that are missing from an already-existing table. This handles the common case
// where a new field is added to the model after the gold table was first written.
func (p *PostgresConnector) EnsureTable(ctx context.Context, creds json.RawMessage, schema, table string, cols []GoldColumn, identityKey string) error {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)

	schemaQ := pgx.Identifier{schema}.Sanitize()
	tableQ := pgx.Identifier{table}.Sanitize()

	if _, err := conn.Exec(ctx, fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", schemaQ)); err != nil {
		return apperrors.NewInternalError("postgres: create schema failed", err)
	}

	defs := make([]string, 0, len(cols))
	for _, c := range cols {
		defs = append(defs, fmt.Sprintf("%s %s", pgx.Identifier{c.Name}.Sanitize(), c.DataType))
	}
	defs = append(defs, fmt.Sprintf("PRIMARY KEY (%s)", pgx.Identifier{identityKey}.Sanitize()))

	ddl := fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s.%s (\n  %s\n)",
		schemaQ, tableQ, strings.Join(defs, ",\n  "))
	if _, err := conn.Exec(ctx, ddl); err != nil {
		return apperrors.NewInternalError("postgres: create gold table failed", err)
	}

	// Add any columns that are in the current model but not yet in the existing
	// table (schema evolution: field added after first materialize).
	for _, c := range cols {
		alter := fmt.Sprintf("ALTER TABLE %s.%s ADD COLUMN IF NOT EXISTS %s %s",
			schemaQ, tableQ, pgx.Identifier{c.Name}.Sanitize(), c.DataType)
		if _, err := conn.Exec(ctx, alter); err != nil {
			return apperrors.NewInternalError(
				fmt.Sprintf("postgres: add column %q failed", c.Name), err)
		}
	}
	return nil
}

// UpsertRows bulk-loads rows into a temp staging table, then merges into the
// gold table deduped by identityKey, preserving existing non-null values.
func (p *PostgresConnector) UpsertRows(ctx context.Context, creds json.RawMessage, schema, table, identityKey string, cols []string, rows []Row) (int, error) {
	if len(rows) == 0 {
		return 0, nil
	}
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return 0, err
	}
	defer conn.Close(ctx)

	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, apperrors.NewInternalError("postgres: begin tx failed", err)
	}
	defer tx.Rollback(ctx)

	goldTable := fmt.Sprintf("%s.%s", pgx.Identifier{schema}.Sanitize(), pgx.Identifier{table}.Sanitize())

	// Staging table inherits gold column types, no constraints; auto-dropped at commit.
	if _, err := tx.Exec(ctx, fmt.Sprintf(
		"CREATE TEMP TABLE _stg ON COMMIT DROP AS SELECT * FROM %s WITH NO DATA", goldTable)); err != nil {
		return 0, apperrors.NewInternalError("postgres: create staging table failed", err)
	}

	// Bulk load via COPY.
	src := make([][]interface{}, len(rows))
	for i, r := range rows {
		vals := make([]interface{}, len(cols))
		for j, c := range cols {
			vals[j] = r[c]
		}
		src[i] = vals
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"_stg"}, cols, pgx.CopyFromRows(src)); err != nil {
		return 0, apperrors.NewInternalError("postgres: copy to staging failed", err)
	}

	// Merge: dedupe on identity, drop null/empty identities, COALESCE non-identity columns.
	idQ := pgx.Identifier{identityKey}.Sanitize()
	colList := make([]string, len(cols))
	for i, c := range cols {
		colList[i] = pgx.Identifier{c}.Sanitize()
	}
	var updates []string
	for _, c := range cols {
		if c == identityKey {
			continue
		}
		cq := pgx.Identifier{c}.Sanitize()
		updates = append(updates, fmt.Sprintf("%s = COALESCE(EXCLUDED.%s, %s.%s)", cq, cq, pgx.Identifier{table}.Sanitize(), cq))
	}

	var onConflict string
	if len(updates) > 0 {
		onConflict = fmt.Sprintf("DO UPDATE SET %s", strings.Join(updates, ", "))
	} else {
		onConflict = "DO NOTHING"
	}

	mergeSQL := fmt.Sprintf(
		"INSERT INTO %s (%s)\n"+
			"SELECT DISTINCT ON (%s) %s FROM _stg\n"+
			"WHERE %s IS NOT NULL\n"+
			"ORDER BY %s\n"+
			"ON CONFLICT (%s) %s",
		goldTable, strings.Join(colList, ", "),
		idQ, strings.Join(colList, ", "),
		idQ, idQ, idQ, onConflict)

	tag, err := tx.Exec(ctx, mergeSQL)
	if err != nil {
		return 0, apperrors.NewInternalError("postgres: merge into gold failed", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, apperrors.NewInternalError("postgres: commit failed", err)
	}
	return int(tag.RowsAffected()), nil
}

// CreateView (re)creates a view over an already-populated base table.
func (p *PostgresConnector) CreateView(ctx context.Context, creds json.RawMessage, schema, view, baseTable string) error {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	ddl := fmt.Sprintf("CREATE OR REPLACE VIEW %s.%s AS SELECT * FROM %s.%s",
		pgx.Identifier{schema}.Sanitize(), pgx.Identifier{view}.Sanitize(),
		pgx.Identifier{schema}.Sanitize(), pgx.Identifier{baseTable}.Sanitize())
	if _, err := conn.Exec(ctx, ddl); err != nil {
		return apperrors.NewInternalError("postgres: create view failed", err)
	}
	return nil
}

func (p *PostgresConnector) QueryRows(ctx context.Context, creds json.RawMessage, sql string, args ...interface{}) ([]Row, error) {
	conn, err := p.connect(ctx, creds)
	if err != nil {
		return nil, err
	}
	defer conn.Close(ctx)
	return queryRows(ctx, conn, sql, args...)
}

// ── helpers ──────────────────────────────────────────────────────────────

// normalizePGValue converts pgx-specific decoded types into plain Go values the
// rest of the engine understands (NUMERIC -> float64).
func normalizePGValue(v interface{}) interface{} {
	if n, ok := v.(pgtype.Numeric); ok {
		f, err := n.Float64Value()
		if err != nil || !f.Valid {
			return nil
		}
		return f.Float64
	}
	return v
}

func qualify(t TableRef) string {
	if t.Schema != "" {
		return pgx.Identifier{t.Schema, t.Name}.Sanitize()
	}
	return pgx.Identifier{t.Name}.Sanitize()
}

func queryRows(ctx context.Context, conn *pgx.Conn, sql string, args ...interface{}) ([]Row, error) {
	rows, err := conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, apperrors.NewInternalError("postgres: query failed", err)
	}
	defer rows.Close()

	fields := rows.FieldDescriptions()
	var out []Row
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, apperrors.NewInternalError("postgres: read row failed", err)
		}
		m := make(Row, len(fields))
		for i, f := range fields {
			m[string(f.Name)] = normalizePGValue(vals[i])
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, apperrors.NewInternalError("postgres: row iteration failed", err)
	}
	return out, nil
}

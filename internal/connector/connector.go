package connector

import (
	"context"
	"encoding/json"
)

// Row is a single record as a column-name → value map.
type Row = map[string]interface{}

// TableRef identifies a source table (or CSV file).
type TableRef struct {
	Schema string // postgres schema, or "" for csv
	Name   string // table name, or csv file name
}

// ColumnInfo is one discovered column.
type ColumnInfo struct {
	Name     string
	DataType string
}

// GoldColumn is one column in the gold (target) table.
type GoldColumn struct {
	Name     string
	DataType string // already a target-dialect type (e.g. TEXT, DOUBLE PRECISION)
}

// Connector is the base interface every driver implements.
type Connector interface {
	Test(ctx context.Context, creds json.RawMessage) error
}

// MetadataConnector adds schema discovery.
type MetadataConnector interface {
	Connector
	ListTables(ctx context.Context, creds json.RawMessage) ([]TableRef, error)
	GetSchema(ctx context.Context, creds json.RawMessage, t TableRef) ([]ColumnInfo, error)
	Preview(ctx context.Context, creds json.RawMessage, t TableRef, limit int) ([]Row, error)
}

// SourceConnector adds projected extraction — the read side of materialization.
type SourceConnector interface {
	MetadataConnector
	// Extract reads the named columns from a source table. Empty columns = all.
	Extract(ctx context.Context, creds json.RawMessage, t TableRef, columns []string) ([]Row, error)
}

// JoinStep is one FK hop: from_table.from_column = to_table.to_column (LEFT JOIN to).
type JoinStep struct {
	FromSchema, FromTable, FromColumn string
	ToSchema, ToTable, ToColumn       string
}

// ProjectedColumn is one column pulled from a (possibly joined) table, output as Alias.
type ProjectedColumn struct {
	Schema, Table, Column, Alias string
}

// JoinSourceConnector extracts a base table LEFT JOINed to related tables,
// grouped by the identity column. Non-identity columns are aggregated (to-many
// safe) so the result is exactly one row per identity. Postgres only.
type JoinSourceConnector interface {
	SourceConnector
	ExtractJoined(ctx context.Context, creds json.RawMessage,
		baseSchema, baseTable, identityColumn, identityAlias string,
		joins []JoinStep, cols []ProjectedColumn) ([]Row, error)
}

// GoldConnector is the write side — only Postgres implements this in the POC.
type GoldConnector interface {
	Connector
	// EnsureTable creates schema+table if absent, with a primary key on identityKey.
	EnsureTable(ctx context.Context, creds json.RawMessage, schema, table string, cols []GoldColumn, identityKey string) error
	// UpsertRows bulk-loads rows and merges them into the gold table keyed by identityKey.
	// Non-null incoming values win; existing values are preserved when the incoming value is null (COALESCE).
	UpsertRows(ctx context.Context, creds json.RawMessage, schema, table, identityKey string, cols []string, rows []Row) (int, error)
	// CreateView creates or replaces a SQL view in the target schema over a base table.
	CreateView(ctx context.Context, creds json.RawMessage, schema, view, baseTable string) error
	// QueryRows runs a parameterized SELECT.
	QueryRows(ctx context.Context, creds json.RawMessage, sql string, args ...interface{}) ([]Row, error)
}

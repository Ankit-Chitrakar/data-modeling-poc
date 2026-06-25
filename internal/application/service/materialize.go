package service

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fortii-ai/data-modeling-poc/internal/connector"
	"github.com/fortii-ai/data-modeling-poc/internal/core/domain"
	"github.com/fortii-ai/data-modeling-poc/internal/core/dto"
	"github.com/fortii-ai/data-modeling-poc/internal/core/ports"
	"github.com/fortii-ai/data-modeling-poc/pkg/apperrors"
	"github.com/google/uuid"
)

// extractConcurrency bounds parallel reads against source connectors.
const extractConcurrency = 4

type mappingPair struct {
	attr      string // physical source column
	field     string // model field name (= gold column name)
	modelType string // string|number|boolean|date
}

type sourceGroup struct {
	connID       uuid.UUID
	schema       string
	table        string // base table
	identityAttr string // base column mapped to the model identity
	pairs        []mappingPair
	joined       []joinedAsset        // non-empty => join group
	joinSteps    []connector.JoinStep // ordered FK hops for the join group
}

// joinedAsset is a related table whose columns are pulled in via a join.
type joinedAsset struct {
	schema string
	table  string
	pairs  []mappingPair
}

type extractResult struct {
	cols    []string
	rows    []connector.Row
	skipped bool
}

type MaterializationService struct {
	connRepo       ports.ConnectionRepository
	modelRepo      ports.ModelRepository
	mappingRepo    ports.FieldAttributeMappingRepository
	syncTargetRepo ports.ModelSyncTargetRepository
	assetRepo      ports.ConnectionAssetRepository
	relRepo        ports.AssetRelationshipRepository
}

func NewMaterializationService(
	connRepo ports.ConnectionRepository,
	modelRepo ports.ModelRepository,
	mappingRepo ports.FieldAttributeMappingRepository,
	syncTargetRepo ports.ModelSyncTargetRepository,
	assetRepo ports.ConnectionAssetRepository,
	relRepo ports.AssetRelationshipRepository,
) ports.MaterializationService {
	return &MaterializationService{
		connRepo:       connRepo,
		modelRepo:      modelRepo,
		mappingRepo:    mappingRepo,
		syncTargetRepo: syncTargetRepo,
		assetRepo:      assetRepo,
		relRepo:        relRepo,
	}
}

func (s *MaterializationService) MaterializeModel(ctx context.Context, modelID uuid.UUID, req *dto.MaterializeRequest) (*dto.MaterializeResponse, error) {
	if err := validateIdentifier(req.TargetSchema, "target_schema"); err != nil {
		return nil, err
	}
	if err := validateIdentifier(req.TargetTable, "target_table"); err != nil {
		return nil, err
	}

	// 1. Confirm identity_key is a real field flagged is_identity_key on this model.
	fields, err := s.modelRepo.ListModelFieldsByModelID(ctx, modelID)
	if err != nil {
		return nil, err
	}
	fieldType := make(map[string]string, len(fields))
	validKey := false
	for _, f := range fields {
		fieldType[f.Name] = f.DataType
		if f.Name == req.IdentityKey && f.IsIdentityKey != nil && *f.IsIdentityKey {
			validKey = true
		}
	}
	if !validKey {
		return nil, apperrors.NewValidationError(
			fmt.Sprintf("identity_key %q is not a field flagged is_identity_key on this model", req.IdentityKey))
	}

	// 2. Catalog mappings across ALL source connections of this model.
	catalog, err := s.mappingRepo.GetCatalogMappingsByModelID(ctx, modelID)
	if err != nil {
		return nil, err
	}
	if len(catalog) == 0 {
		return nil, apperrors.NewValidationError("no field mappings found for this model")
	}

	// 3. Target columns + source groups (resolving multi-table joins).
	goldCols, groups, err := s.planGroups(ctx, catalog, req.IdentityKey)
	if err != nil {
		return nil, err
	}

	// Output as a physical table (default) or a view over a backing table.
	materializedAs := strings.ToLower(strings.TrimSpace(req.MaterializedAs))
	if materializedAs == "" {
		materializedAs = "table"
	}
	if materializedAs != "table" && materializedAs != "view" {
		return nil, apperrors.NewValidationError(`materialized_as must be "table" or "view"`)
	}
	baseTable := req.TargetTable
	if materializedAs == "view" {
		baseTable = req.TargetTable + "_data" // view sits on top of this backing data table
		if err := validateIdentifier(baseTable, "backing table"); err != nil {
			return nil, err
		}
	}

	// 4. Resolve target connection and ensure the backing table exists.
	goldConn, err := s.connRepo.GetConnectionByID(ctx, req.TargetConnectionID)
	if err != nil {
		return nil, apperrors.NewValidationError("target_connection_id invalid: " + err.Error())
	}
	gc, err := connector.GetGold(goldConn.ConnectorType)
	if err != nil {
		return nil, err
	}
	// Guard against a table/view name collision from a prior run with the other mode.
	if err := assertTargetObjectKind(ctx, gc, goldConn.Config, req.TargetSchema, req.TargetTable, materializedAs); err != nil {
		return nil, err
	}
	if err := gc.EnsureTable(ctx, goldConn.Config, req.TargetSchema, baseTable, goldCols, req.IdentityKey); err != nil {
		return nil, err
	}

	// 5. Phase A — extract + transform every source group in parallel (read-only, safe).
	results := make([]extractResult, len(groups))
	connCache := newConnCache(s.connRepo)
	var (
		mu      sync.Mutex
		firstErr error
		wg      sync.WaitGroup
		sem     = make(chan struct{}, extractConcurrency)
	)
	for i, g := range groups {
		wg.Add(1)
		go func(i int, g sourceGroup) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			res, err := s.extractGroup(ctx, connCache, g, req.IdentityKey, fieldType)
			if err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
				return
			}
			results[i] = res
		}(i, g)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	// 6. Phase B — merge every group in memory (the same COALESCE merge the
	// preview shows), validate against the model's field rules, DROP any row with
	// a violation, then write only the clean rows. Invalid data never reaches the
	// output. Counting which groups contributed mirrors the old per-group loop.
	columns := make([]string, len(goldCols))
	for i, c := range goldCols {
		columns[i] = c.Name
	}
	for i, g := range groups {
		if results[i].skipped {
			log.Printf("[materialize] SKIP table=%s.%s — identity_key %q not mapped here", g.schema, g.table, req.IdentityKey)
		}
	}
	mergedRows, skipped := mergeResults(results, columns, req.IdentityKey)
	merged := len(results) - skipped
	if merged == 0 {
		return nil, apperrors.NewValidationError(
			fmt.Sprintf("identity_key %q matched no source table — target created but empty, sync target not saved", req.IdentityKey))
	}

	// Validate the merged rows; exclude every row that breaks any rule.
	violations := validateRows(fields, mergedRows, req.IdentityKey)
	badRow := make(map[int]bool, len(violations))
	for _, v := range violations {
		badRow[v.RowIndex] = true
	}
	valid := make([]connector.Row, 0, len(mergedRows))
	for i, r := range mergedRows {
		if badRow[i] {
			continue
		}
		valid = append(valid, r)
	}
	rejected := len(mergedRows) - len(valid)

	totalRows := 0
	if len(valid) > 0 {
		n, err := gc.UpsertRows(ctx, goldConn.Config, req.TargetSchema, baseTable, req.IdentityKey, columns, valid)
		if err != nil {
			return nil, err
		}
		totalRows = n
	}
	log.Printf("[materialize] %s.%s written=%d rejected=%d (validation) sources=%d",
		req.TargetSchema, baseTable, totalRows, rejected, merged)

	// 7. For view mode, (re)create the view over the backing table.
	if materializedAs == "view" {
		if err := gc.CreateView(ctx, goldConn.Config, req.TargetSchema, req.TargetTable, baseTable); err != nil {
			return nil, err
		}
	}

	// 8. Record where this model's output now lives.
	if err := s.syncTargetRepo.UpsertModelSyncTarget(ctx, &domain.ModelSyncTarget{
		ID:                 uuid.New(),
		ModelID:            modelID,
		TargetConnectionID: req.TargetConnectionID,
		TargetSchema:       req.TargetSchema,
		TargetTable:        req.TargetTable,
		IdentityKey:        req.IdentityKey,
		MaterializedAs:     materializedAs,
		SyncedAt:           time.Now().UTC(),
	}); err != nil {
		return nil, apperrors.NewInternalError("merge succeeded but failed to persist sync target", err)
	}

	return &dto.MaterializeResponse{
		TargetSchema:   req.TargetSchema,
		TargetTable:    req.TargetTable,
		MaterializedAs: materializedAs,
		TablesMerged:   merged,
		TablesSkipped:  skipped,
		RowsUpserted:   totalRows,
		RowsRejected:   rejected,
	}, nil
}

// BrowseMaterialized reads back paginated rows from a model's materialized output.
func (s *MaterializationService) BrowseMaterialized(ctx context.Context, modelID uuid.UUID, req *dto.MaterializedDataRequest) (*dto.MaterializedDataResponse, error) {
	target, err := s.syncTargetRepo.GetModelSyncTarget(ctx, modelID)
	if err != nil {
		return nil, err
	}
	conn, err := s.connRepo.GetConnectionByID(ctx, target.TargetConnectionID)
	if err != nil {
		return nil, err
	}
	gc, err := connector.GetGold(conn.ConnectorType)
	if err != nil {
		return nil, err
	}

	limit := req.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	// Optional filter on ANY model field — validated against the model's real
	// fields so an arbitrary/unknown column can never reach the SQL.
	where := ""
	var args []interface{}
	if col := strings.TrimSpace(req.FilterColumn); col != "" {
		if err := validateIdentifier(col, "filter_column"); err != nil {
			return nil, err
		}
		fields, err := s.modelRepo.ListModelFieldsByModelID(ctx, modelID)
		if err != nil {
			return nil, err
		}
		known := false
		for _, f := range fields {
			if f.Name == col {
				known = true
				break
			}
		}
		if !known {
			return nil, apperrors.NewValidationError(fmt.Sprintf("filter_column %q is not a field on this model", col))
		}
		op := strings.ToLower(strings.TrimSpace(req.FilterOp))
		if op == "like" {
			// case-insensitive partial match
			where = fmt.Sprintf("WHERE %s::text ILIKE $1", pgQuote(col))
			args = append(args, "%"+req.FilterValue+"%")
		} else { // eq (default)
			where = fmt.Sprintf("WHERE %s::text = $1", pgQuote(col))
			args = append(args, req.FilterValue)
		}
	}

	// schema/table came from validated materialize input; limit/offset are ints.
	query := fmt.Sprintf("SELECT * FROM %s.%s %s LIMIT %d OFFSET %d",
		pgQuote(target.TargetSchema), pgQuote(target.TargetTable), where, limit, offset)
	rows, err := gc.QueryRows(ctx, conn.Config, query, args...)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read materialized data", err)
	}

	return &dto.MaterializedDataResponse{
		ModelID:        modelID.String(),
		TargetSchema:   target.TargetSchema,
		TargetTable:    target.TargetTable,
		MaterializedAs: target.MaterializedAs,
		Count:          len(rows),
		Limit:          limit,
		Offset:         offset,
		Data:           rows,
	}, nil
}

// GetMaterializedRecord returns the single materialized row whose identity_key
// column equals identityValue. Fully generic: table, identity column and value
// type all come from the saved sync target — nothing is hard-coded per model.
func (s *MaterializationService) GetMaterializedRecord(ctx context.Context, modelID uuid.UUID, identityValue string) (*dto.MaterializedRecordResponse, error) {
	target, err := s.syncTargetRepo.GetModelSyncTarget(ctx, modelID)
	if err != nil {
		return nil, err
	}
	if err := validateIdentifier(target.IdentityKey, "identity_key"); err != nil {
		return nil, err
	}
	conn, err := s.connRepo.GetConnectionByID(ctx, target.TargetConnectionID)
	if err != nil {
		return nil, err
	}
	gc, err := connector.GetGold(conn.ConnectorType)
	if err != nil {
		return nil, err
	}
	// ::text cast keeps the lookup type-agnostic — string, number or uuid identities all match.
	query := fmt.Sprintf("SELECT * FROM %s.%s WHERE %s::text = $1 LIMIT 1",
		pgQuote(target.TargetSchema), pgQuote(target.TargetTable), pgQuote(target.IdentityKey))
	rows, err := gc.QueryRows(ctx, conn.Config, query, identityValue)
	if err != nil {
		return nil, apperrors.NewInternalError("failed to read materialized record", err)
	}
	if len(rows) == 0 {
		return nil, apperrors.NewNotFoundError(fmt.Sprintf(
			"no record with %s = %q in %s.%s", target.IdentityKey, identityValue, target.TargetSchema, target.TargetTable))
	}
	return &dto.MaterializedRecordResponse{
		ModelID:        modelID.String(),
		TargetSchema:   target.TargetSchema,
		TargetTable:    target.TargetTable,
		MaterializedAs: target.MaterializedAs,
		IdentityKey:    target.IdentityKey,
		IdentityValue:  identityValue,
		Found:          true,
		Data:           rows[0],
	}, nil
}

// ListMaterializedOutputs returns every object written by materialization,
// including the backing "<table>_data" table behind any view. The frontend uses
// this to keep a model's own output out of the list of mappable sources.
func (s *MaterializationService) ListMaterializedOutputs(ctx context.Context) ([]dto.MaterializedOutput, error) {
	targets, err := s.syncTargetRepo.ListAllModelSyncTargets(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]dto.MaterializedOutput, 0, len(targets))
	for _, t := range targets {
		cid := t.TargetConnectionID.String()
		out = append(out, dto.MaterializedOutput{ConnectionID: cid, Schema: t.TargetSchema, Table: t.TargetTable})
		if strings.EqualFold(t.MaterializedAs, "view") {
			out = append(out, dto.MaterializedOutput{ConnectionID: cid, Schema: t.TargetSchema, Table: t.TargetTable + "_data"})
		}
	}
	return out, nil
}

// pgQuote wraps an already-validated identifier in double quotes.
func pgQuote(s string) string { return `"` + s + `"` }

// assertTargetObjectKind blocks a table↔view name collision: if an object with
// the target name already exists as the *other* kind, fail with a clear message
// rather than a confusing Postgres error mid-write.
func assertTargetObjectKind(ctx context.Context, gc connector.GoldConnector, creds []byte, schema, name, want string) error {
	rows, err := gc.QueryRows(ctx,
		creds,
		"SELECT table_type FROM information_schema.tables WHERE table_schema = $1 AND table_name = $2",
		schema, name)
	if err != nil || len(rows) == 0 {
		return nil // can't determine / doesn't exist → let normal path proceed
	}
	existing := strings.ToUpper(fmt.Sprintf("%v", rows[0]["table_type"])) // "BASE TABLE" | "VIEW"
	isView := strings.Contains(existing, "VIEW")
	if want == "view" && !isView {
		return apperrors.NewValidationError(fmt.Sprintf(
			"%s.%s already exists as a table — drop it or choose another name to materialize as a view", schema, name))
	}
	if want == "table" && isView {
		return apperrors.NewValidationError(fmt.Sprintf(
			"%s.%s already exists as a view — drop it or choose another name to materialize as a table", schema, name))
	}
	return nil
}

// extractGroup reads + cleans one source group into gold-shaped rows. A group
// with joined assets is read via a single aggregated join query.
func (s *MaterializationService) extractGroup(ctx context.Context, cache *connCache, g sourceGroup, identityKey string, fieldType map[string]string) (extractResult, error) {
	if g.identityAttr == "" {
		return extractResult{skipped: true}, nil
	}
	conn, err := cache.get(ctx, g.connID)
	if err != nil {
		return extractResult{}, err
	}
	sc, err := connector.GetSource(conn.ConnectorType)
	if err != nil {
		return extractResult{}, err
	}

	// ── Join group: aggregated multi-table read ──
	if len(g.joined) > 0 {
		js, ok := sc.(connector.JoinSourceConnector)
		if !ok {
			return extractResult{}, apperrors.NewValidationError("joins require a postgres source connection")
		}
		var projs []connector.ProjectedColumn
		cols := []string{identityKey}
		for _, p := range g.pairs {
			if p.field == identityKey {
				continue
			}
			projs = append(projs, connector.ProjectedColumn{Schema: g.schema, Table: g.table, Column: p.attr, Alias: p.field})
			cols = append(cols, p.field)
		}
		for _, ja := range g.joined {
			for _, p := range ja.pairs {
				projs = append(projs, connector.ProjectedColumn{Schema: ja.schema, Table: ja.table, Column: p.attr, Alias: p.field})
				cols = append(cols, p.field)
			}
		}
		raw, err := js.ExtractJoined(ctx, conn.Config, g.schema, g.table, g.identityAttr, identityKey, g.joinSteps, projs)
		if err != nil {
			return extractResult{}, apperrors.NewInternalError(fmt.Sprintf("join extract failed for %s.%s", g.schema, g.table), err)
		}
		out := make([]connector.Row, 0, len(raw))
		for _, r := range raw {
			if isJunkIdentity(r[identityKey]) {
				continue
			}
			out = append(out, r)
		}
		return extractResult{cols: cols, rows: out}, nil
	}

	// ── Plain group: single-table projected read ──
	srcCols := make([]string, 0, len(g.pairs))
	for _, p := range g.pairs {
		srcCols = append(srcCols, p.attr)
	}
	raw, err := sc.Extract(ctx, conn.Config, connector.TableRef{Schema: g.schema, Name: g.table}, srcCols)
	if err != nil {
		return extractResult{}, apperrors.NewInternalError(
			fmt.Sprintf("extract failed for %s.%s", g.schema, g.table), err)
	}

	colSet := map[string]bool{}
	for _, p := range g.pairs {
		colSet[p.field] = true
	}
	cols := make([]string, 0, len(colSet))
	for c := range colSet {
		cols = append(cols, c)
	}
	sort.Strings(cols)

	out := make([]connector.Row, 0, len(raw))
	for _, r := range raw {
		row := make(connector.Row, len(g.pairs))
		for _, p := range g.pairs {
			row[p.field] = coerceValue(p.modelType, r[p.attr])
		}
		if isJunkIdentity(row[identityKey]) {
			continue
		}
		out = append(out, row)
	}
	return extractResult{cols: cols, rows: out}, nil
}

// mAsset is a mapped source table with the columns this model pulls from it.
type mAsset struct {
	schema, table, path string
	pairs               []mappingPair
	hasIdentity         bool
	identityAttr        string
}

// planGroups turns the catalog into gold columns + source groups, resolving
// multi-table joins: columns mapped from a table that lacks the identity are
// pulled in by joining (via defined relationships) to a base table that has it.
// Joined columns are aggregated (to-many safe) and become TEXT in gold.
func (s *MaterializationService) planGroups(ctx context.Context, catalog []*domain.CatalogMappingView, identityKey string) ([]connector.GoldColumn, []sourceGroup, error) {
	// distinct field order + declared type
	var fieldOrder []string
	fieldType := map[string]string{}
	seenField := map[string]bool{}
	for _, v := range catalog {
		if !seenField[v.FieldName] {
			seenField[v.FieldName] = true
			fieldOrder = append(fieldOrder, v.FieldName)
			fieldType[v.FieldName] = v.FieldDataType
		}
	}

	// catalog -> per connection -> per asset(path)
	byConn := map[uuid.UUID]map[string]*mAsset{}
	var connOrder []uuid.UUID
	for _, v := range catalog {
		am := byConn[v.ConnectionID]
		if am == nil {
			am = map[string]*mAsset{}
			byConn[v.ConnectionID] = am
			connOrder = append(connOrder, v.ConnectionID)
		}
		a := am[v.AssetPath]
		if a == nil {
			a = &mAsset{schema: v.AssetSchema, table: v.AssetName, path: v.AssetPath}
			am[v.AssetPath] = a
		}
		dup := false
		for _, p := range a.pairs {
			if p.field == v.FieldName {
				dup = true
				break
			}
		}
		if !dup {
			a.pairs = append(a.pairs, mappingPair{attr: v.AttributeName, field: v.FieldName, modelType: v.FieldDataType})
		}
		if v.FieldName == identityKey {
			a.hasIdentity = true
			a.identityAttr = v.AttributeName
		}
	}

	tkey := func(schema, table string) string { return schema + "\x00" + table }
	joinedFields := map[string]bool{}
	var groups []sourceGroup

	for _, connID := range connOrder {
		am := byConn[connID]
		rels, err := s.relRepo.ListAssetRelationshipsByConnection(ctx, connID)
		if err != nil {
			return nil, nil, err
		}
		adj := map[string][]connector.JoinStep{}
		for _, r := range rels {
			fk := tkey(r.FromSchema, r.FromTable)
			adj[fk] = append(adj[fk], connector.JoinStep{
				FromSchema: r.FromSchema, FromTable: r.FromTable, FromColumn: r.FromColumn,
				ToSchema: r.ToSchema, ToTable: r.ToTable, ToColumn: r.ToColumn,
			})
		}

		// deterministic asset order
		var paths []string
		for p := range am {
			paths = append(paths, p)
		}
		sort.Strings(paths)

		var baseKeys []string
		baseByKey := map[string]*mAsset{}
		var nonID []*mAsset
		for _, p := range paths {
			a := am[p]
			if a.hasIdentity {
				k := tkey(a.schema, a.table)
				if baseByKey[k] == nil {
					baseKeys = append(baseKeys, k)
					baseByKey[k] = a
				}
			} else {
				nonID = append(nonID, a)
			}
		}

		type plan struct {
			base   *mAsset
			joined []*mAsset
			steps  []connector.JoinStep
		}
		plans := map[string]*plan{}
		for _, k := range baseKeys {
			plans[k] = &plan{base: baseByKey[k]}
		}

		assigned := map[string]bool{}
		for _, bk := range baseKeys {
			type qitem struct {
				key  string
				path []connector.JoinStep
			}
			visited := map[string]bool{bk: true}
			queue := []qitem{{key: bk}}
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				for _, st := range adj[cur.key] {
					tk := tkey(st.ToSchema, st.ToTable)
					if visited[tk] {
						continue
					}
					visited[tk] = true
					np := append(append([]connector.JoinStep{}, cur.path...), st)
					for _, na := range nonID {
						if !assigned[na.path] && tkey(na.schema, na.table) == tk {
							assigned[na.path] = true
							plans[bk].joined = append(plans[bk].joined, na)
							plans[bk].steps = appendSteps(plans[bk].steps, np)
						}
					}
					queue = append(queue, qitem{key: tk, path: np})
				}
			}
		}

		for _, bk := range baseKeys {
			pl := plans[bk]
			g := sourceGroup{
				connID:       connID,
				schema:       pl.base.schema,
				table:        pl.base.table,
				identityAttr: pl.base.identityAttr,
				pairs:        pl.base.pairs,
			}
			if len(pl.joined) > 0 {
				g.joinSteps = pl.steps
				for _, ja := range pl.joined {
					g.joined = append(g.joined, joinedAsset{schema: ja.schema, table: ja.table, pairs: ja.pairs})
					for _, p := range ja.pairs {
						joinedFields[p.field] = true
					}
				}
				for _, p := range pl.base.pairs {
					if p.field != identityKey {
						joinedFields[p.field] = true
					}
				}
			}
			groups = append(groups, g)
		}
		for _, na := range nonID {
			if !assigned[na.path] {
				log.Printf("[plan] conn=%s table=%s has no join path from an identity table — columns skipped", connID, na.table)
			}
		}
	}

	var goldCols []connector.GoldColumn
	for _, f := range fieldOrder {
		typ := modelTypeToPG(fieldType[f])
		if joinedFields[f] {
			typ = "TEXT" // aggregated join output is text
		}
		goldCols = append(goldCols, connector.GoldColumn{Name: f, DataType: typ})
	}
	return goldCols, groups, nil
}

func appendSteps(dst, src []connector.JoinStep) []connector.JoinStep {
	for _, s := range src {
		found := false
		for _, d := range dst {
			if d == s {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, s)
		}
	}
	return dst
}

// connCache memoizes connection lookups within a single materialize run.
type connCache struct {
	repo  ports.ConnectionRepository
	mu    sync.Mutex
	cache map[uuid.UUID]*domain.Connection
}

func newConnCache(repo ports.ConnectionRepository) *connCache {
	return &connCache{repo: repo, cache: map[uuid.UUID]*domain.Connection{}}
}

func (c *connCache) get(ctx context.Context, id uuid.UUID) (*domain.Connection, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if conn, ok := c.cache[id]; ok {
		return conn, nil
	}
	conn, err := c.repo.GetConnectionByID(ctx, id)
	if err != nil {
		return nil, err
	}
	c.cache[id] = conn
	return conn, nil
}

# API Reference

Base URL: `http://localhost:8081/api/v1`
Success envelope: `{ "data": ... }` (lists add `"meta": {limit,offset}`).
Error envelope: `{ "error": { "kind": "...", "message": "..." } }` with a matching HTTP status.

Flow: **Connect → Discover → Model → Map → Preview → Materialize (table|view) → Browse.**

---

## Health
```
GET /health   → { "status": "healthy" }
GET /ready    → { "status": "ready" }
```

---

## Connections

### POST /connections
```jsonc
// postgres by URL (reads every schema in that database)
{ "name":"hr-core", "connector_type":"postgres",
  "config": { "url":"postgres://cdp:cdp@postgres:5432/hr_core?sslmode=disable" } }
// postgres by fields
{ "name":"hr-core", "connector_type":"postgres",
  "config": { "host":"postgres","port":"5432","user":"cdp","password":"cdp","dbname":"hr_core","sslmode":"disable" } }
// csv (path under CSV_BASE_DIR; "." = mounted root)
{ "name":"people-csv", "connector_type":"csv", "config": { "path":"." } }
```
```jsonc
// 201 — password masked on read
{ "data": { "id":"...","name":"hr-core","connector_type":"postgres",
  "config": { "url":"postgres://cdp:***@postgres:5432/hr_core?sslmode=disable" } } }
```

### GET /connections  ·  GET /connections/:id  ·  DELETE /connections/:id (→204)

### POST /connections/:id/test
```jsonc
{ "data": { "success": true, "message": "connection test passed" } }
```

### POST /connections/:id/sync — discover tables + columns (all schemas)
```jsonc
{ "data": { "connection_id":"...", "tables_synced":3, "attributes_synced":19,
  "assets":[ { "id":"...","name":"employees","asset_type":"table","schema_name":"hr","path":"hr.employees" } ] } }
```

### POST /connections/:id/upload — upload a CSV (multipart/form-data, field `file`)
```bash
curl -F "file=@team.csv" http://localhost:8081/api/v1/connections/<csv-conn-id>/upload
```
Returns the same shape as `/sync` after re-discovering.

### GET /connections/:id/assets  ·  GET /connection-assets/:asset_id/attributes
```jsonc
{ "data": [ { "id":"...","name":"employee_id","data_type":"text" } ] }
```

### GET /connections/:id/preview?schema=hr&table=employees
```jsonc
{ "data": [ { "employee_id":"E0001","first_name":"Hana","work_email":"hana.adams0@company.com" } ] }
```

---

## Models

### POST /models   `{ "name":"Employee360", "description":"..." }`
### GET /models  ·  GET /models/:id  ·  PUT /models/:id  ·  DELETE /models/:id (→204)

---

## Model fields (with dynamic rules)

### POST /models/:id/fields
`data_type`: `string | number | boolean | date`. `is_identity_key:true` = **primary key**
(implies not-null + unique). `rules` optional.
```jsonc
{ "name":"employee_id", "data_type":"string", "is_identity_key":true }
{ "name":"work_email",  "data_type":"string", "rules":{ "not_null":true } }
{ "name":"base_salary", "data_type":"number", "rules":{ "min":0, "max":500000 } }
{ "name":"status",      "data_type":"string", "rules":{ "enum":["active","on_leave","terminated"] } }
```
```jsonc
// 201
{ "data": { "id":"...","name":"work_email","data_type":"string",
  "is_identity_key":false, "rules":{ "not_null":true } } }
```
Rule keys: `not_null`, `unique`, `min`, `max` (number), `regex` (string), `enum` (string list).

### GET /models/:id/fields  ·  GET/PUT/DELETE /model-fields/:field_id

---

## Mappings

### POST /field-attribute-mappings   `{ "field_id":"...", "attribute_id":"..." }`
A field may map to **many** source columns (one per source) — they are merged.

### DELETE /field-attribute-mappings/:id (→204)  ·  GET /model-fields/:id/mappings

### GET /models/:id/catalog — fields + **rules** + sources
```jsonc
{ "data": [
  { "field_name":"employee_id","field_data_type":"string","is_identity_key":true,"rules":{},
    "attribute_name":"employee_id","asset_name":"employees","asset_schema":"hr","connector_type":"postgres" },
  { "field_name":"work_email","field_data_type":"string","rules":{"not_null":true},
    "attribute_name":"work_email","asset_name":"employees","connector_type":"postgres" }
] }
```

---

## Relationships (multi-table joins, within one database)

Link related tables so a model field can be sourced from a **joined** table
(e.g. `allocations → projects → clients`). The engine plans the SQL join and
**aggregates** to-many values into one row per identity. Both assets must be in
the same connection.

### POST /asset-relationships
```jsonc
{ "connection_id":"<ops-conn>",
  "from_asset_id":"<allocations asset id>", "from_column":"project_id",
  "to_asset_id":"<projects asset id>",      "to_column":"project_id" }
// 201 → { "data": { "id":"...","from_table":"allocations","from_column":"project_id",
//                   "to_table":"projects","to_column":"project_id" } }
```
### GET /connections/:id/relationships  ·  DELETE /asset-relationships/:id (→204)

Then map a field to a column in the related table (e.g. `project_name` →
`projects.project_name`). At materialize/preview the engine joins
`allocations→projects→clients`, groups by the identity, and outputs e.g.
`project_name = "Atlas, Nimbus"` (aggregated TEXT). Joined columns are always text.

---

## Preview (dry-run + validation, no write)

### POST /models/:id/preview   `{ "identity_key":"employee_id", "limit":100 }`
`identity_key` optional (defaults to the single primary-key field).
```jsonc
{ "data": {
  "identity_key":"employee_id",
  "columns":["employee_id","first_name","work_email","base_salary","laptop_brand","city"],
  "sources_merged":5, "sources_skipped":0,
  "row_count":200, "valid_rows":192, "violation_count":8,
  "violations":[
    { "row_index":7, "identity":"E0008", "field":"work_email", "rule":"not_null",
      "value":null, "message":"value is required but null/empty" } ],
  "rows":[ { "employee_id":"E0001","first_name":"Hana","work_email":"hana.adams0@company.com",
             "base_salary":66000,"laptop_brand":null,"city":"Bengaluru" } ] } }
```

---

## Materialize (write to any target — table or view)

### POST /models/:id/materialize
```jsonc
{ "target_connection_id":"<any-postgres-conn>", "target_schema":"public",
  "target_table":"employee_360", "identity_key":"employee_id",
  "materialized_as":"view" }      // "table" (default) or "view"
```
```jsonc
{ "data": { "target_schema":"public","target_table":"employee_360","materialized_as":"view",
  "tables_merged":5,"tables_skipped":0,"rows_upserted":977 } }
// rows_upserted = rows processed across sources; the deduped output has one row per identity.
```
- **table** → physical table `target_table`, merged + deduped (`ON CONFLICT … COALESCE`).
- **view** → backing table `target_table_data` + `CREATE OR REPLACE VIEW target_table`.

The target can be any existing Postgres connection, or a new one you create first via
`POST /connections` (e.g. a different database / server).

---

## Browse materialized output

### POST /models/:id/data   `{ "limit":50, "offset":0 }`

Optional filter on **any** model field (validated against the model's fields, so an
unknown column can't reach SQL). `filter_op`: `eq` (default, exact) or `like`
(case-insensitive contains). Works for any value type via a `::text` cast.
```jsonc
{ "limit":50, "offset":0,
  "filter_column":"city", "filter_value":"Bengaluru", "filter_op":"eq" }
```
```jsonc
{ "data": { "model_id":"...","target_schema":"public","target_table":"employee_360",
  "materialized_as":"view","count":50,"limit":50,"offset":0,
  "data":[ { "employee_id":"E0001", ... } ] } }
```

### GET /models/:id/data/:identity_value — one full record by identifier

Generic lookup: the table, identity column and value type all come from the saved
sync target, so it works for **any** model and **any** identifier (string, number,
uuid). 404 if no row matches.
```jsonc
// GET /models/<id>/data/E0001
{ "data": { "model_id":"...","target_schema":"public","target_table":"employee_360",
  "materialized_as":"view","identity_key":"employee_id","identity_value":"E0001",
  "found":true, "data": { "employee_id":"E0001","first_name":"Hana", ... } } }
```

### GET /materialized-outputs — list every materialized object

Used to exclude a model's own output tables/views from the list of mappable
sources. Includes the `<table>_data` backing table behind any view.
```jsonc
{ "data": [ { "connection_id":"...","schema":"public","table":"employee_360" },
            { "connection_id":"...","schema":"public","table":"employee_360_data" } ] }
```

---

## Errors
| Status | kind | when |
|---|---|---|
| 400 | validation_error | bad body / identifier, failed connection test, rule mismatch, `materialized_as` not table/view |
| 403 | forbidden | editing a system-defined model |
| 404 | not_found | unknown id / no materialized output yet (`/data` before materialize) |
| 409 | conflict | duplicate unique (e.g. model name) |
| 500 | internal_error / database_error | extract / merge / db failure |

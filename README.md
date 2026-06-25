# Data Modeling Studio — Multi-Source → any database (table or view)

A dynamic data-modeling platform. An end user **uploads a CSV** or **pastes a
Postgres connection URL**; the system discovers every schema/table/column. The
user then **builds a custom model**, sets **dynamic validation rules** (not-null,
unique, regex, min/max, enum) and a **primary key**, **maps** each field across
**different sources**, **previews** the merged result live (validated), and
finally **materializes it into any target database as a TABLE or a VIEW**.

Nothing about the model is hard-coded — it is whatever the user defines.

Sources are heterogeneous, so the engine **Extracts** rows from each source
connector → bulk-**Loads** them into a Postgres staging temp table → **Upserts**
into the target (`INSERT … ON CONFLICT … DO UPDATE` with `COALESCE`). All
dialect-specific SQL lives inside the connector adapter, never in the service.

**New here?** Read **[GUIDE.md](GUIDE.md)** — a complete "what you can do" walkthrough.

Two folders: **backend** = this Go module (repo root); **frontend** = `frontend/`.

## Stack

- Go 1.25, Gin, `pgx/v5` (plain repositories — no codegen)
- PostgreSQL (control plane + materialization targets)
- Connectors: **Postgres** (source + target, via URL **or** discrete fields),
  **CSV** (source, **file upload** or mounted dir). SAP HANA = clean interface
  slot (`internal/connector/hana.go`).
- **Frontend**: pure HTML/CSS/JS wizard in `frontend/` (served by nginx).
- Fully dockerized: `docker compose up` boots Postgres, runs migrations, starts
  the API **and** the frontend.

### Ports (host)

| Service | URL |
|---|---|
| Frontend (wizard UI) | http://localhost:3000 |
| API | http://localhost:8081 |
| PostgreSQL | localhost:**5435** — user/pass `cdp`/`cdp` |

Host ports 8081/5435 dodge clashes with a locally installed Postgres (5432) or an
app on 8080. Container-internal ports are unchanged.

## Quick start

```bash
docker compose up --build      # postgres + migrate + api + frontend
```
Open the wizard UI: **http://localhost:3000**  ·  API check: `curl localhost:8081/health`.

## Demo data (HRMS, 3 sources, 200+ rows each)

On first boot the Postgres container seeds **two source databases** and an empty
**target**:

- `hr_core` — schema `hr`: `employees` (200), `salaries` (200), `departments` (14)
- `ops` — schema `it`: `laptops`, `id_cards`; schema `projects`: `projects`,
  `clients`, `allocations` (405)
- CSV (mounted `/data/csv`): `employee_personal.csv` (200), `performance.csv` (200)
- `target_db` — empty target database

Shared key across every source: `employee_id`. Source URLs (host `postgres` inside Docker):
```
postgres://cdp:cdp@postgres:5432/hr_core?sslmode=disable
postgres://cdp:cdp@postgres:5432/ops?sslmode=disable
postgres://cdp:cdp@postgres:5432/target_db?sslmode=disable
```
Regenerate / resize the seed: edit `scripts/gen_seed.py`, then `make seed` + `make down-clean up`.

## Architecture (hexagonal)

```
cmd/server            composition root
internal/core         domain · dto · ports (interfaces)
internal/connector    Connector / MetadataConnector / SourceConnector / GoldConnector + registry
internal/application  repository (pgx) · service (preview/validation · materialize · browse)
internal/http         handler · router
migrations            schema (000003 = field rules, 000004 = table/view)
scripts               gen_seed.py (HRMS demo) · init-db.sql (generated) · smoke.py
data/csv              CSV sources (mounted rw — uploads land here)
frontend              pure HTML/CSS/JS wizard (served by nginx)
GUIDE.md · API.md · postman_collection.json
```

Pipeline: **Connect → Discover → Model → Map → Preview → Materialize (table|view) → Browse.**

## Key API endpoints

| Method | Path | Purpose |
|---|---|---|
| POST | `/api/v1/connections` | create a source/target connection (`config.url` or fields) |
| POST | `/api/v1/connections/:id/test` | test connectivity |
| POST | `/api/v1/connections/:id/sync` | discover tables + columns (all schemas) |
| POST | `/api/v1/connections/:id/upload` | upload a CSV (multipart `file`) → re-syncs |
| GET | `/api/v1/connections/:id/assets` · `/connection-assets/:id/attributes` | browse schema |
| GET | `/api/v1/connections/:id/preview?schema=&table=` | preview raw source rows |
| POST/GET/PUT/DELETE | `/api/v1/models[/:id]` | model CRUD |
| POST/GET | `/api/v1/models/:id/fields` | field create/list (+ `rules`, `is_identity_key`) |
| GET | `/api/v1/models/:id/catalog` | fields + rules + sources |
| POST | `/api/v1/field-attribute-mappings` | map a field to a source column |
| POST | `/api/v1/models/:id/preview` | dry-run merge + validation report (no write) |
| POST | `/api/v1/models/:id/materialize` | write target as `table` or `view` |
| POST | `/api/v1/models/:id/data` | browse the materialized output (paginated) |

Full reference: **[API.md](API.md)**. Postman: **[postman_collection.json](postman_collection.json)**.

### Field rules (per field, enforced in preview)

```jsonc
{ "name":"work_email", "data_type":"string", "is_identity_key":false,
  "rules": { "not_null":true, "unique":false, "regex":"^[^@]+@[^@]+\\.[^@]+$",
             "enum":["active","on_leave"], "min":0, "max":100 } }
```
`is_identity_key:true` is the **primary key** (implies not-null + unique).

### Materialize request

```json
{ "target_connection_id":"<any-postgres-conn>", "target_schema":"public",
  "target_table":"employee_360", "identity_key":"employee_id",
  "materialized_as":"view" }
```
`materialized_as`: `table` (physical, deduped+merged) or `view` (view over a
backing `<table>_data`). Target can be any connection or a new one you add by URL.

## Data-optimisation built in

- dedupe by identity (`DISTINCT ON`) + junk/empty identity filtering
- type coercion + cleaning during load (bad values → NULL)
- `COALESCE` merge so non-null source values enrich without clobbering
- bulk `CopyFrom` into a staging temp table + single set-based `ON CONFLICT` upsert
- primary key / unique index on the identity key
- bounded-concurrency parallel source extraction
- **dynamic per-field validation** (not-null / unique / regex / min-max / enum),
  surfaced as a violation report by the **preview** endpoint before any write

## Verify

```bash
python scripts/smoke.py      # or: make smoke
```
Connects all 3 demo sources, builds + maps an `Employee360` model, previews 200
rows (with `work_email` not-null violations), materializes a **view** into
`target_db.public.employee_360`, and browses it back.

## Adding a connector (e.g. SAP HANA)

Implement `SourceConnector` (and `GoldConnector` if it can be a target) on a new
struct in `internal/connector/`, then register it in `registry.go`. Nothing else
changes. See `hana.go` for the stubbed slot.

## POC caveats

- Single seeded `default` account; no authn/authz on the API; CORS open.
- Connection `config` (incl. URL with password) is stored plaintext, masked only
  on read responses — encrypt before anything production-like.
- Materialization is synchronous and per-request; no scheduler.

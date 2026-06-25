# RUNBOOK — Build the **Employee360** model end-to-end (UI)

Goal: from 4 independent sources (2 Postgres DBs + 2 CSVs), hand-pick the
attributes that matter, map them onto **one clean custom model**, link related
tables with joins, prove it in the catalog + live preview, then **ship** it to a
target database — with invalid rows automatically dropped.

Drive everything from the UI: **http://localhost:3000**.

Flow (6 steps):
**1 Connect sources → 2 Build model → 3 Relationships → 4 Map fields → 5 Catalog & preview → 6 Ship & browse.**

The stack boots clean — only raw **source data** is preseeded. You build the
connections, model, mappings and output yourself with this runbook.

---

## 1. Sources at a glance (5 connections)

| # | Connection name | Type | Enter in the UI |
|---|---|---|---|
| 1 | **hr-info** | PostgreSQL URL | `postgres://cdp:cdp@postgres:5432/hr_core?sslmode=disable` |
| 2 | **company-ops** | PostgreSQL URL | `postgres://cdp:cdp@postgres:5432/ops?sslmode=disable` |
| 3 | **employee-pii** | CSV upload | `data/csv/employee_personal.csv` |
| 4 | **employee-performance** | CSV upload | `data/csv/performance.csv` |
| ★ | **target-database** (output) | PostgreSQL URL | `postgres://cdp:cdp@postgres:5432/target_db?sslmode=disable` |

> Host is `postgres:5432` because the API runs inside Docker. From DBeaver / your
> laptop use `localhost:5435` (same user/pass `cdp` / `cdp`).

**Every column each source has** (you map a curated subset):

```
hr-info  (postgres db: hr_core)
  hr.employees    employee_id, first_name, last_name, work_email,
                  department_id, manager_id, job_title, employment_type,
                  hire_date, status
  hr.salaries     employee_id, base_salary, currency, bonus_pct, effective_date
  hr.departments  department_id, dept_name, cost_center, location

company-ops  (postgres db: ops)
  it.laptops          asset_tag, employee_id, brand, model, serial_no, assigned_date
  it.id_cards         card_id, employee_id, access_level, issued_date, expiry_date
  projects.clients    client_id, client_name, industry, country
  projects.projects   project_id, project_name, client_id, status, start_date
  projects.allocations allocation_id, employee_id, project_id, role, allocation_pct

employee-pii  (CSV)
  employee_personal   employee_id, personal_email, phone, date_of_birth,
                      city, country, emergency_contact

employee-performance  (CSV)
  performance         employee_id, review_cycle, rating, reviewer
```

Shared key across **everything**: **`employee_id`**.

---

## 2. The model — Employee360 (20 fields)

Each field names its **source of truth**. Note three deliberate **renames**
(`hire_date → date_of_joining`, `phone → contact_number`, `dept_name →
department_name`) — the model name need not match the source column.

| Field | Type | Rules | Source → table → column |
|---|---|---|---|
| `employee_id` | string | 🔑 PK, not_null | maps to **every** base table (see step 4) |
| `first_name` | string | — | hr-info → `hr.employees` → `first_name` |
| `last_name` | string | — | hr-info → `hr.employees` → `last_name` |
| `work_email` | string | not_null, unique, regex `^[^@]+@[^@]+\.[^@]+$` | hr-info → `hr.employees` → `work_email` |
| `job_title` | string | — | hr-info → `hr.employees` → `job_title` |
| `manager_id` | string | — | hr-info → `hr.employees` → `manager_id` |
| `status` | string | enum `active, inactive, on_leave` | hr-info → `hr.employees` → `status` |
| `date_of_joining` | date | — | hr-info → `hr.employees` → `hire_date` |
| `base_salary` | number | min `0` | hr-info → `hr.salaries` → `base_salary` |
| `currency` | string | — | hr-info → `hr.salaries` → `currency` |
| `department_name` | string | — *(joined)* | hr-info → `hr.departments` → `dept_name` |
| `access_level` | string | — | company-ops → `it.id_cards` → `access_level` |
| `role` | string | — *(aggregated)* | company-ops → `projects.allocations` → `role` |
| `project_name` | string | — *(joined, aggregated)* | company-ops → `projects.projects` → `project_name` |
| `client_name` | string | — *(joined, aggregated)* | company-ops → `projects.clients` → `client_name` |
| `city` | string | — | employee-pii → `employee_personal` → `city` |
| `country` | string | — | employee-pii → `employee_personal` → `country` |
| `contact_number` | string | regex | employee-pii → `employee_personal` → `phone` |
| `rating` | number | min `1`, max `5` | employee-performance → `performance` → `rating` |
| `reviewer` | string | — | employee-performance → `performance` → `reviewer` |

The three *(joined)* fields live in tables that **don't carry `employee_id`** —
they're reached via the joins defined in step 3. `role` lives on
`projects.allocations` (which *does* carry `employee_id` and is the join base), so
it needs no extra link — it's aggregated automatically because that table already
has the project/client join chain. An employee with many allocations → one cell
like `"Product Owner, QA, Tech Lead"`.

---

## Step 1 — Connect sources

1. **PostgreSQL URL** tab → name `hr-info`, paste URL #1 → **Connect & discover**.
2. Repeat for `company-ops` (URL #2) and `target-database` (★).
3. **CSV upload** tab → name `employee-pii` → drop `employee_personal.csv` → **Upload & discover**.
4. **CSV upload** tab → name `employee-performance` → drop `performance.csv` → **Upload & discover**.
5. Expand each card → confirm columns match section 1.

**Verify:** 5 connections. `hr-info` = 3 tables, `company-ops` = 5 tables,
`employee-pii` = 1 table (7 cols), `employee-performance` = 1 table (4 cols),
`target-database` = 0 tables (empty until you ship).

> Tip: **Refresh** re-discovers each connection against its live DB — it also
> *removes* tables you dropped, so the counts always mirror reality.

## Step 2 — Build model

1. **New model** → name **Employee360**, description *Unified employee record* → **Create model**.
2. Select **Employee360** as the active model.
3. Add the **20 fields** from section 2. For each: name, type, and any rules
   (🔑 PK, not_null, unique, enum, min/max, regex). Use **Advanced validation
   rules** for regex / min / max / enum. Edit later with ✎.
4. Set `employee_id` = **🔑 Primary key** + **not_null**.

**Verify:** 20 fields, exactly one 🔑. `work_email` shows not_null+unique+regex,
`status` shows enum(3), `rating` shows min 1/max 5, `base_salary` min 0,
`contact_number` regex.

## Step 3 — Relationships (the joins)

Three of your fields live in tables that have **no `employee_id`**
(`project_name`, `client_name`, `department_name`). Define the foreign-key path
so the engine can reach them. (Joins are within one database.)

**On `company-ops`:**
1. From `allocations.project_id` → To `projects.project_id` → **+ Add link**.
2. From `projects.client_id` → To `clients.client_id` → **+ Add link**.

**On `hr-info`:**
3. From `employees.department_id` → To `departments.department_id` → **+ Add link**.

Each link shows as a card (`allocations → projects`, `projects → clients`,
`employees → departments`). The engine writes the SQL join for you and
aggregates many-to-one values into one cell (an employee on several projects →
`"Project Atlas, Project Nimbus"`).

## Step 4 — Map fields

For each field pick **source → table → column** then **+ Map**.

**Identity fan-out — map `employee_id` to every base table** so each one lines up
on the same key:
`hr.employees`, `hr.salaries`, `it.id_cards`, `it.laptops`,
`projects.allocations`, `employee_personal`, `performance`. (Mapping it to
`allocations` is what anchors the project/client join chain.)

**Then map each business field to its single source** (section 2 table). Watch
the **coverage bar** reach **20 / 20 mapped**. Remember the renames:
`date_of_joining ← hire_date`, `contact_number ← phone`,
`department_name ← dept_name`.

**Verify:** 20/20 mapped; `project_name` / `client_name` / `department_name` are
fed from joined tables; `role` (from `allocations`) shows as aggregated.

## Step 5 — Catalog & preview

1. **Catalog** lists every field with type, key, rules, and the exact source
   column + connection feeding it — the contract. Scroll and confirm each row
   points at the source you intended.
2. **Generate preview** → live merged rows assembled across all sources + joins.
   Nothing is written yet.
3. **Validation issues** tab — every issue is a real rule break against live
   data (e.g. `status = terminated` not in the enum, `work_email` null). These
   rows will be **dropped at ship time** (step 6), not written.

**Review checklist:**
- [ ] 20 fields in the catalog, one 🔑.
- [ ] Each field's source column is the intended one (note the 3 renames).
- [ ] Rows look assembled (HR + salary + id_card + CSV + projects on one row).
- [ ] Multi-project employees show aggregated `project_name` / `client_name`.
- [ ] You understand the listed validation issues (they won't reach the output).

## Step 6 — Ship & browse

1. **Target database** → pick `target-database`.
2. **Schema** `public`, **Object name** `employee360`, **Primary key** `employee_id`.
3. **Output type**:
   - **Table** — physical copy, deduped + merged.
   - **View** — a live SQL view; also creates a `<name>_data` table that holds
     the merged rows (the view reads from it).
4. **Materialize.** Results show **rows written**, **rejected (invalid)**,
   object type, sources merged. Invalid rows (the step-5 issues) are **dropped**
   — only clean rows land. One object name can't be both a table and a view;
   pick a new name or drop the old object to switch modes.
5. **Materialized output** card — page through rows, and **filter by any column**
   (e.g. `city` contains `lon`, `status` equals `active`, `rating` equals `5`).

**Verify the ship** (DBeaver / psql on `localhost:5435`, db `target_db`):

```sql
SELECT count(*) FROM public.employee360;                       -- clean rows only
SELECT count(*) FROM public.employee360 WHERE status NOT IN ('active','inactive','on_leave'); -- 0
SELECT * FROM public.employee360 WHERE employee_id = 'E0001';  -- one assembled row
```

Clean row count + zero rule-breakers in the output = ship is correct.

---

## Reset to a clean environment

```bash
docker compose down -v && docker compose up --build
```

Wipes all connections / models / mappings / outputs and re-seeds the **source
data only**. Reopen http://localhost:3000 for a fresh run.

> CSV note: if `data/csv/employee_personal.csv` / `performance.csv` are missing,
> regenerate them with `python scripts/gen_seed.py` before re-uploading.

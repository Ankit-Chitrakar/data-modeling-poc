#!/usr/bin/env python3
"""HRMS end-to-end smoke test (stdlib only). Needs a running `docker compose up`.

Builds an Employee 360 model across THREE sources (Postgres hr_core, Postgres ops,
CSV files), maps fields with validation rules, previews, materializes as a VIEW
into the target_db, then browses the result. Usage: python scripts/smoke.py
"""
import json, os, sys, uuid, urllib.request

BASE = os.environ.get("BASE", "http://localhost:8081/api/v1")


def call(method, path, body=None):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(BASE + path, data=data, method=method,
                                 headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(req) as r:
        raw = r.read()
        return json.loads(raw) if raw else None


def post(p, b): return call("POST", p, b)
def get(p): return call("GET", p)


def conn(name, ctype, config):
    """Reuse an existing connection by name (names are unique), else create it."""
    existing = next((c for c in (get("/connections")["data"] or []) if c["name"] == name), None)
    if existing:
        return existing["id"]
    return post("/connections", {"name": name, "connector_type": ctype, "config": config})["data"]["id"]


def pg(name, db):
    return conn(name, "postgres", {"url": f"postgres://cdp:cdp@postgres:5432/{db}?sslmode=disable"})


def attr(conn, asset_name, col):
    aid = next(a["id"] for a in get(f"/connections/{conn}/assets")["data"] if a["name"] == asset_name)
    return next(a["id"] for a in get(f"/connection-assets/{aid}/attributes")["data"] if a["name"] == col)


def main():
    print("== connect 3 sources ==")
    hr = pg("hr-core", "hr_core")
    ops = pg("ops", "ops")
    csv = conn("people-csv", "csv", {"path": "."})
    wh = pg("target_db", "target_db")
    for c, label in ((hr, "hr_core"), (ops, "ops"), (csv, "csv")):
        s = post(f"/connections/{c}/sync", {})["data"]
        print(f"  {label:8} -> {s['tables_synced']} tables, {s['attributes_synced']} columns")

    print("== build Employee 360 model with rules ==")
    model = post("/models", {"name": "Employee360-" + uuid.uuid4().hex[:6],
                             "description": "Unified employee record"})["data"]["id"]

    def field(name, dt, pk=False, rules=None):
        return post(f"/models/{model}/fields", {"name": name, "data_type": dt,
                    "is_identity_key": pk, "rules": rules or {}})["data"]["id"]

    f = {
        "employee_id": field("employee_id", "string", pk=True),
        "first_name": field("first_name", "string"),
        "last_name": field("last_name", "string"),
        "work_email": field("work_email", "string", rules={"not_null": True}),  # ~8 nulls -> violations
        "department_id": field("department_id", "number"),
        "job_title": field("job_title", "string"),
        "base_salary": field("base_salary", "number", rules={"min": 0}),
        "laptop_brand": field("laptop_brand", "string"),
        "personal_email": field("personal_email", "string"),
        "phone": field("phone", "string"),
        "city": field("city", "string"),
        "rating": field("rating", "number", rules={"min": 1, "max": 5}),
    }

    def m(fname, conn, asset, col):
        post("/field-attribute-mappings", {"field_id": f[fname], "attribute_id": attr(conn, asset, col)})

    print("== map fields across hr_core / ops / csv ==")
    # identity present in every source table so each contributes
    m("employee_id", hr, "employees", "employee_id")
    m("employee_id", hr, "salaries", "employee_id")
    m("employee_id", ops, "laptops", "employee_id")
    m("employee_id", csv, "employee_personal", "employee_id")
    m("employee_id", csv, "performance", "employee_id")
    m("first_name", hr, "employees", "first_name")
    m("last_name", hr, "employees", "last_name")
    m("work_email", hr, "employees", "work_email")
    m("department_id", hr, "employees", "department_id")
    m("job_title", hr, "employees", "job_title")
    m("base_salary", hr, "salaries", "base_salary")
    m("laptop_brand", ops, "laptops", "brand")
    m("personal_email", csv, "employee_personal", "personal_email")
    m("phone", csv, "employee_personal", "phone")
    m("city", csv, "employee_personal", "city")
    m("rating", csv, "performance", "rating")

    print("== preview (dry-run + validation) ==")
    pv = post(f"/models/{model}/preview", {"identity_key": "employee_id", "limit": 100})["data"]
    print(json.dumps({k: pv[k] for k in ("columns", "sources_merged", "row_count", "valid_rows", "violation_count")}, indent=2))
    for v in pv["violations"][:4]:
        print(f"   row {v['row_index']:>3} {v['identity']:<6} {v['field']:<10} {v['rule']:<8} value={v['value']!r}")
    print("  sample row:", json.dumps(pv["rows"][0]))

    print("== materialize as VIEW into target_db ==")
    mat = post(f"/models/{model}/materialize", {"target_connection_id": wh, "target_schema": "public",
               "target_table": "employee_360", "identity_key": "employee_id", "materialized_as": "view"})["data"]
    print("  ", json.dumps(mat))

    print("== browse materialized view ==")
    data = post(f"/models/{model}/data", {"limit": 3, "offset": 0})["data"]
    print(f"  {data['target_schema']}.{data['target_table']} ({data['materialized_as']}), showing {data['count']}:")
    for row in data["data"]:
        print("   ", json.dumps(row))


if __name__ == "__main__":
    try:
        main()
    except urllib.error.HTTPError as e:
        print("HTTP", e.code, e.read().decode(), file=sys.stderr); sys.exit(1)

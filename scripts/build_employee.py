#!/usr/bin/env python3
"""Builds the full Employee master model across hr_core + ops + csv, including
multi-table JOINS (employee -> allocation -> project -> client), then materializes
and shows one assembled row. stdlib only."""
import json, os, sys, uuid, urllib.request

BASE = os.environ.get("BASE", "http://localhost:8081/api/v1")


def call(m, p, b=None):
    data = json.dumps(b).encode() if b is not None else None
    r = urllib.request.Request(BASE + p, data=data, method=m, headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(r) as resp:
        raw = resp.read()
        return json.loads(raw) if raw else None


def post(p, b): return call("POST", p, b)
def get(p): return call("GET", p)


def conn(name, ctype, cfg):
    ex = next((c for c in (get("/connections")["data"] or []) if c["name"] == name), None)
    return ex["id"] if ex else post("/connections", {"name": name, "connector_type": ctype, "config": cfg})["data"]["id"]


def pg(name, db): return conn(name, "postgres", {"url": f"postgres://cdp:cdp@postgres:5432/{db}?sslmode=disable"})
def asset(c, name): return next(a["id"] for a in get(f"/connections/{c}/assets")["data"] if a["name"] == name)
def attr(c, tbl, col):
    aid = asset(c, tbl)
    return next(a["id"] for a in get(f"/connection-assets/{aid}/attributes")["data"] if a["name"] == col)


def main():
    print("== sources ==")
    hr, ops, csv, tgt = pg("hr-core", "hr_core"), pg("ops", "ops"), conn("people-csv", "csv", {"path": "."}), pg("target_db", "target_db")
    for c in (hr, ops, csv):
        post(f"/connections/{c}/sync", {})

    print("== relationships (ops): allocations->projects->clients ==")
    def rel(frm_t, frm_c, to_t, to_c):
        try:
            post("/asset-relationships", {"connection_id": ops, "from_asset_id": asset(ops, frm_t),
                 "from_column": frm_c, "to_asset_id": asset(ops, to_t), "to_column": to_c})
            print(f"   {frm_t}.{frm_c} -> {to_t}.{to_c}")
        except urllib.error.HTTPError as e:
            print("   (exists)" if e.code == 409 else e.read().decode())
    rel("allocations", "project_id", "projects", "project_id")
    rel("projects", "client_id", "clients", "client_id")

    print("== model + fields ==")
    model = post("/models", {"name": "EmployeeMaster-" + uuid.uuid4().hex[:6]})["data"]["id"]
    def field(n, t, pk=False, rules=None):
        post(f"/models/{model}/fields", {"name": n, "data_type": t, "is_identity_key": pk, "rules": rules or {}})
    field("employee_id", "string", pk=True)
    for n in ["first_name", "last_name", "work_email", "job_title", "manager_id", "employment_type", "status"]:
        field(n, "string")
    field("department_id", "number"); field("hire_date", "date")
    field("base_salary", "number", rules={"min": 0}); field("currency", "string"); field("bonus_pct", "number")
    for n in ["personal_email", "phone", "city", "country"]:
        field(n, "string")
    field("date_of_birth", "date")
    for n in ["laptop_brand", "laptop_asset_tag", "laptop_serial_no", "card_id", "access_level"]:
        field(n, "string")
    field("rating", "number")
    # joined (aggregated -> string)
    for n in ["role", "allocation_pct", "project_name", "client_name", "client_industry"]:
        field(n, "string")

    print("== mappings ==")
    fids = {f["name"]: f["id"] for f in get(f"/models/{model}/fields")["data"]}
    def m(fname, c, tbl, col): post("/field-attribute-mappings", {"field_id": fids[fname], "attribute_id": attr(c, tbl, col)})
    # identity into every base table (incl allocations = join base)
    for c, tbl in [(hr, "employees"), (hr, "salaries"), (ops, "laptops"), (ops, "id_cards"),
                   (ops, "allocations"), (csv, "employee_personal"), (csv, "performance")]:
        m("employee_id", c, tbl, "employee_id")
    for n in ["first_name", "last_name", "work_email", "job_title", "manager_id", "employment_type", "status", "department_id", "hire_date"]:
        m(n, hr, "employees", n)
    m("base_salary", hr, "salaries", "base_salary"); m("currency", hr, "salaries", "currency"); m("bonus_pct", hr, "salaries", "bonus_pct")
    for n in ["personal_email", "phone", "city", "country", "date_of_birth"]:
        m(n, csv, "employee_personal", n)
    m("rating", csv, "performance", "rating")
    m("laptop_brand", ops, "laptops", "brand"); m("laptop_asset_tag", ops, "laptops", "asset_tag"); m("laptop_serial_no", ops, "laptops", "serial_no")
    m("card_id", ops, "id_cards", "card_id"); m("access_level", ops, "id_cards", "access_level")
    m("role", ops, "allocations", "role"); m("allocation_pct", ops, "allocations", "allocation_pct")
    m("project_name", ops, "projects", "project_name")
    m("client_name", ops, "clients", "client_name"); m("client_industry", ops, "clients", "industry")

    print("== materialize (table) ==")
    r = post(f"/models/{model}/materialize", {"target_connection_id": tgt, "target_schema": "public",
             "target_table": "employee_master", "identity_key": "employee_id", "materialized_as": "table"})["data"]
    print("  ", json.dumps(r))

    print("== an assembled employee row (note aggregated projects/clients) ==")
    data = post(f"/models/{model}/data", {"limit": 200, "offset": 0})["data"]["data"]
    # pick someone on multiple projects
    multi = sorted(data, key=lambda r: -len(str(r.get("project_name") or "")))[0]
    print(json.dumps(multi, indent=2))


if __name__ == "__main__":
    try:
        main()
    except urllib.error.HTTPError as e:
        print("HTTP", e.code, e.read().decode(), file=sys.stderr); sys.exit(1)

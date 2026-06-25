#!/usr/bin/env python3
"""Generate the HRMS demo dataset across multiple heterogeneous sources.

Writes:
  scripts/init-db.sql          two Postgres source DBs (hr_core, ops) + target_db target
  data/csv/employee_personal.csv
  data/csv/performance.csv

Run from the repo root:  python scripts/gen_seed.py
Then rebuild the stack:  docker compose down -v && docker compose up --build
"""
import csv
import os
import random
from datetime import date, timedelta

random.seed(42)
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
N_EMP = 200

FIRST = ["Aarav","Bella","Chen","Diego","Elena","Farah","Gabriel","Hana","Ivan","Julia",
         "Kabir","Lena","Marco","Nina","Omar","Priya","Quentin","Rosa","Sami","Tara",
         "Umar","Vera","Wei","Xenia","Yusuf","Zoe","Amir","Bianca","Carlos","Divya",
         "Erik","Fatima","Goran","Helena","Ravi","Sofia","Tomas","Uma","Viktor","Wendy"]
LAST = ["Adams","Brooks","Chen","Diaz","Evans","Farah","Gomez","Haddad","Ivanov","Jensen",
        "Khan","Lopez","Martins","Nair","Olsen","Patel","Quinn","Rossi","Singh","Tan",
        "Ueda","Vargas","Wang","Xu","Yilmaz","Zhang","Mendez","Kozlov","Berg","Nguyen"]
DEPARTMENTS = [
    ("Engineering","CC-100","Bengaluru"),("Product","CC-110","San Francisco"),
    ("Design","CC-120","Berlin"),("Sales","CC-130","London"),("Marketing","CC-140","New York"),
    ("Human Resources","CC-150","Singapore"),("Finance","CC-160","Dubai"),("Legal","CC-170","Toronto"),
    ("IT","CC-180","Bengaluru"),("Operations","CC-190","Madrid"),("Customer Support","CC-200","Manila"),
    ("Data & Analytics","CC-210","Amsterdam"),("Security","CC-220","Tel Aviv"),("Research","CC-230","Zurich")]
TITLES = ["Engineer","Senior Engineer","Staff Engineer","Manager","Director","Analyst",
          "Senior Analyst","Lead","Associate","Specialist","Coordinator","Architect"]
EMP_TYPES = ["full_time","contractor","intern","part_time"]
STATUSES = ["active","active","active","active","on_leave","terminated"]
CITIES = [("Bengaluru","India"),("San Francisco","USA"),("Berlin","Germany"),("London","UK"),
          ("New York","USA"),("Singapore","Singapore"),("Dubai","UAE"),("Toronto","Canada"),
          ("Madrid","Spain"),("Manila","Philippines"),("Amsterdam","Netherlands"),("Zurich","Switzerland")]
BRANDS = [("Apple","MacBook Pro 14"),("Apple","MacBook Air M3"),("Dell","Latitude 7440"),
          ("Lenovo","ThinkPad X1"),("HP","EliteBook 840"),("Microsoft","Surface Laptop 6")]
ACCESS = ["standard","standard","standard","elevated","admin"]
ROLES = ["Developer","Tech Lead","QA","Designer","Product Owner","Scrum Master","Analyst","Consultant"]
INDUSTRIES = ["Banking","Retail","Healthcare","Telecom","Insurance","Logistics","Energy",
              "Media","Manufacturing","Gov","Education","Travel","Gaming","Pharma","Automotive"]
PROJECT_WORDS = ["Atlas","Nimbus","Falcon","Orion","Vertex","Pulse","Quantum","Horizon","Catalyst",
                 "Beacon","Forge","Summit","Cobalt","Echo","Zenith","Helix","Prism","Nova","Aero","Delta"]
CLIENT_SUFFIX = ["Corp","Group","Holdings","Industries","Labs","Partners","Systems","Global"]


def rand_date(y0, y1):
    start = date(y0, 1, 1)
    return start + timedelta(days=random.randint(0, (date(y1, 12, 31) - start).days))


def sql_str(v):
    if v is None:
        return "NULL"
    return "'" + str(v).replace("'", "''") + "'"


def insert(table, cols, rows):
    out = [f"INSERT INTO {table} ({', '.join(cols)}) VALUES"]
    vals = []
    for r in rows:
        vals.append("  (" + ", ".join(sql_str(x) if not isinstance(x, (int, float)) or isinstance(x, bool)
                                       else str(x) for x in r) + ")")
    return out[0] + "\n" + ",\n".join(vals) + ";\n"


# ── Build employees (shared employee_id across every source) ───────────────
emp_ids = [f"E{n:04d}" for n in range(1, N_EMP + 1)]
managers = emp_ids[:16]  # first 16 are managers (department heads / leads)
employees, salaries, personal, performance = [], [], [], []
laptops, id_cards, allocations = [], [], []

for i, eid in enumerate(emp_ids):
    fn, ln = random.choice(FIRST), random.choice(LAST)
    dept = random.randint(1, len(DEPARTMENTS))
    mgr = None if eid in managers else random.choice(managers)
    title = "Director" if eid in managers else random.choice(TITLES)
    etype = random.choices(EMP_TYPES, weights=[70, 15, 10, 5])[0]
    status = random.choice(STATUSES)
    hire = rand_date(2015, 2024)
    # ~8 employees have NULL work_email (to demonstrate not_null violations + CSV enrichment)
    work_email = None if i % 25 == 7 else f"{fn.lower()}.{ln.lower()}{i}@company.com"
    employees.append((eid, fn, ln, work_email, dept, mgr, title, etype, hire.isoformat(), status))

    salaries.append((eid, random.randint(40, 220) * 1000, random.choice(["USD","EUR","INR","GBP"]),
                     round(random.uniform(0, 0.25), 2), rand_date(2023, 2024).isoformat()))

    city, country = random.choice(CITIES)
    personal.append({"employee_id": eid, "personal_email": f"{fn.lower()}.{ln.lower()}{i}@gmail.com",
                     "phone": f"+{random.randint(1,99)}-{random.randint(200,999)}-{random.randint(1000,9999)}",
                     "date_of_birth": rand_date(1970, 2001).isoformat(), "city": city, "country": country,
                     "emergency_contact": f"+{random.randint(1,99)}-{random.randint(200,999)}-{random.randint(1000,9999)}"})

    performance.append({"employee_id": eid, "review_cycle": random.choice(["2024-H1","2024-H2","2023-H2"]),
                        "rating": random.choice([2,3,3,3,4,4,5]), "reviewer": random.choice(managers)})

    if i % 9 != 0:  # ~89% have a laptop
        brand, model = random.choice(BRANDS)
        laptops.append((f"LT-{2000+i}", eid, brand, model, f"SN{random.randint(10**7,10**8-1)}",
                        rand_date(2021, 2024).isoformat()))

    id_cards.append((f"IDC-{5000+i}", eid, random.choice(ACCESS),
                     rand_date(2020, 2023).isoformat(), rand_date(2025, 2027).isoformat()))

# ── Clients + projects + allocations ───────────────────────────────────────
clients = []
for c in range(1, 16):
    clients.append((f"CL-{c:03d}", f"{random.choice(PROJECT_WORDS)} {random.choice(CLIENT_SUFFIX)}",
                    random.choice(INDUSTRIES), random.choice(CITIES)[1]))
projects = []
for p in range(1, 31):
    projects.append((f"PRJ-{p:03d}", f"Project {random.choice(PROJECT_WORDS)}",
                     f"CL-{random.randint(1,15):03d}", random.choice(["active","active","planning","closed"]),
                     rand_date(2022, 2024).isoformat()))
alloc_n = 0
for eid in emp_ids:
    for _ in range(random.randint(1, 3)):  # each employee on 1-3 projects
        alloc_n += 1
        allocations.append((f"AL-{alloc_n:05d}", eid, f"PRJ-{random.randint(1,30):03d}",
                            random.choice(ROLES), random.choice([20,30,50,80,100])))

# ── Write init-db.sql ──────────────────────────────────────────────────────
sql = []
sql.append("-- AUTO-GENERATED by scripts/gen_seed.py -- HRMS multi-source demo.\n"
           "-- Two Postgres source databases + a target_db target, all on one instance.\n")
sql.append("CREATE DATABASE hr_core;")
sql.append("CREATE DATABASE ops;")
sql.append("CREATE DATABASE target_db;\n")

# hr_core
sql.append("\\connect hr_core\n")
sql.append("CREATE SCHEMA hr;")
sql.append("""CREATE TABLE hr.departments (
  department_id INT PRIMARY KEY, dept_name TEXT NOT NULL, cost_center TEXT, location TEXT);""")
sql.append(insert("hr.departments", ["department_id","dept_name","cost_center","location"],
                  [(i + 1, d[0], d[1], d[2]) for i, d in enumerate(DEPARTMENTS)]))
sql.append("""CREATE TABLE hr.employees (
  employee_id TEXT PRIMARY KEY, first_name TEXT, last_name TEXT, work_email TEXT,
  department_id INT, manager_id TEXT, job_title TEXT, employment_type TEXT,
  hire_date DATE, status TEXT);""")
sql.append(insert("hr.employees",
                  ["employee_id","first_name","last_name","work_email","department_id","manager_id",
                   "job_title","employment_type","hire_date","status"], employees))
sql.append("""CREATE TABLE hr.salaries (
  employee_id TEXT PRIMARY KEY, base_salary INT, currency TEXT, bonus_pct NUMERIC, effective_date DATE);""")
sql.append(insert("hr.salaries", ["employee_id","base_salary","currency","bonus_pct","effective_date"], salaries))

# ops
sql.append("\n\\connect ops\n")
sql.append("CREATE SCHEMA it;")
sql.append("CREATE SCHEMA projects;")
sql.append("""CREATE TABLE it.laptops (
  asset_tag TEXT PRIMARY KEY, employee_id TEXT, brand TEXT, model TEXT, serial_no TEXT, assigned_date DATE);""")
sql.append(insert("it.laptops", ["asset_tag","employee_id","brand","model","serial_no","assigned_date"], laptops))
sql.append("""CREATE TABLE it.id_cards (
  card_id TEXT PRIMARY KEY, employee_id TEXT, access_level TEXT, issued_date DATE, expiry_date DATE);""")
sql.append(insert("it.id_cards", ["card_id","employee_id","access_level","issued_date","expiry_date"], id_cards))
sql.append("""CREATE TABLE projects.clients (
  client_id TEXT PRIMARY KEY, client_name TEXT, industry TEXT, country TEXT);""")
sql.append(insert("projects.clients", ["client_id","client_name","industry","country"], clients))
sql.append("""CREATE TABLE projects.projects (
  project_id TEXT PRIMARY KEY, project_name TEXT, client_id TEXT, status TEXT, start_date DATE);""")
sql.append(insert("projects.projects", ["project_id","project_name","client_id","status","start_date"], projects))
sql.append("""CREATE TABLE projects.allocations (
  allocation_id TEXT PRIMARY KEY, employee_id TEXT, project_id TEXT, role TEXT, allocation_pct INT);""")
sql.append(insert("projects.allocations", ["allocation_id","employee_id","project_id","role","allocation_pct"], allocations))

with open(os.path.join(ROOT, "scripts", "init-db.sql"), "w", newline="\n") as f:
    f.write("\n".join(sql))

# ── Write CSV sources ──────────────────────────────────────────────────────
csv_dir = os.path.join(ROOT, "data", "csv")
os.makedirs(csv_dir, exist_ok=True)
# remove stale demo CSVs from the old customer domain
for old in ("contacts.csv", "orders.csv", "vips.csv"):
    p = os.path.join(csv_dir, old)
    if os.path.exists(p):
        os.remove(p)

with open(os.path.join(csv_dir, "employee_personal.csv"), "w", newline="") as f:
    w = csv.DictWriter(f, fieldnames=["employee_id","personal_email","phone","date_of_birth","city","country","emergency_contact"])
    w.writeheader(); w.writerows(personal)

with open(os.path.join(csv_dir, "performance.csv"), "w", newline="") as f:
    w = csv.DictWriter(f, fieldnames=["employee_id","review_cycle","rating","reviewer"])
    w.writeheader(); w.writerows(performance)

print(f"employees={len(employees)} salaries={len(salaries)} laptops={len(laptops)} "
      f"id_cards={len(id_cards)} clients={len(clients)} projects={len(projects)} "
      f"allocations={len(allocations)} personal={len(personal)} performance={len(performance)}")
print("wrote scripts/init-db.sql, data/csv/employee_personal.csv, data/csv/performance.csv")

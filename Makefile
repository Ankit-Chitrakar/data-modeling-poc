.PHONY: tidy build run up down down-clean logs rebuild migrate-up migrate-down seed smoke clean-csv

DB_URL ?= postgres://cdp:cdp@localhost:5435/cdp?sslmode=disable

tidy:
	go mod tidy

build:
	go build ./...

run:
	go run ./cmd/server

up:
	docker compose up --build -d

down:
	docker compose down
	$(MAKE) clean-csv

# Wipe volumes too (fresh HRMS sources + target_db on next up)
down-clean:
	docker compose down -v
	$(MAKE) clean-csv

# Empty every uploaded CSV folder/file under data/csv (keeps the dir itself).
# Re-run `python scripts/gen_seed.py` to restore the base seed CSVs before re-uploading.
clean-csv:
	rm -rf data/csv/*

logs:
	docker compose logs -f app

rebuild:
	docker compose up --build -d app

# Local migration helpers (requires golang-migrate installed locally)
migrate-up:
	migrate -path migrations -database "$(DB_URL)" up

migrate-down:
	migrate -path migrations -database "$(DB_URL)" down 1

# Regenerate the HRMS demo seed (init-db.sql + CSVs). Re-run down-clean + up after.
seed:
	python scripts/gen_seed.py

# End-to-end smoke test against a running stack (stdlib only, no jq).
smoke:
	python scripts/smoke.py

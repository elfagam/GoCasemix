.PHONY: help dev build-backend test-backend migrate-up migrate-down docker-up docker-down

COMPOSE_FILE := deploy/docker-compose.yml
BACKEND_DIR  := backend
DATABASE_URL ?= postgres://casemix:change_me_postgres_password@localhost:5432/casemix_hub?sslmode=disable

help:
	@echo "Casemix Data Hub (RSAS iDRG Q1 2027) — Makefile Targets"
	@echo "  make dev           Run backend API locally (go run ./cmd/api)"
	@echo "  make build-backend Build API and Worker binaries into backend/bin/"
	@echo "  make test-backend  Run all Go unit tests with race detector"
	@echo "  make migrate-up    Apply all PostgreSQL up migrations via psql"
	@echo "  make migrate-down  Rollback all PostgreSQL migrations via psql"
	@echo "  make docker-up     Start PostgreSQL, API, Worker, and Frontend via Docker Compose"
	@echo "  make docker-down   Stop and remove Docker Compose containers"

dev:
	cd $(BACKEND_DIR) && go run ./cmd/api

build-backend:
	mkdir -p $(BACKEND_DIR)/bin
	cd $(BACKEND_DIR) && go build -o bin/casemix-api ./cmd/api
	cd $(BACKEND_DIR) && go build -o bin/casemix-worker ./cmd/worker

test-backend:
	cd $(BACKEND_DIR) && go test -v -race ./...

migrate-up:
	@for f in $(BACKEND_DIR)/migrations/*.up.sql; do \
		echo "Applying $$f..."; \
		psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -f "$$f" || exit 1; \
	done

migrate-down:
	@for f in $$(ls -r $(BACKEND_DIR)/migrations/*.down.sql); do \
		echo "Rolling back $$f..."; \
		psql "$(DATABASE_URL)" -v ON_ERROR_STOP=1 -f "$$f" || exit 1; \
	done

docker-up:
	docker compose -f $(COMPOSE_FILE) --env-file .env up -d --build

docker-down:
	docker compose -f $(COMPOSE_FILE) down

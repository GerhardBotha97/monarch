SHELL := /bin/bash
.DEFAULT_GOAL := help

# Load local configuration when present.
ifneq (,$(wildcard .env))
include .env
export
endif

GATEWAY_DIR := apps/gateway
WEB_DIR := apps/web
DATABASE_URL ?= postgres://monarch:monarch@localhost:5432/monarch?sslmode=disable
MIGRATIONS_DIR ?= ../../database/migrations

.PHONY: help init dev-db migrate migrate-down run-api run-worker run-web up down logs ps test test-go test-web test-e2e smoke build lint backup lab-up lab-down lab-logs clean

help: ## Show available targets
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

init: ## Create .env from the example
	@test -f .env || cp .env.example .env
	@echo "Created .env (review the bootstrap credentials before first login)."

dev-db: ## Start PostgreSQL only
	docker compose up -d db

migrate: ## Apply database migrations
	cd $(GATEWAY_DIR) && MONARCH_DATABASE_URL="$(DATABASE_URL)" MIGRATIONS_DIR="$(MIGRATIONS_DIR)" go run ./cmd/migrate up

migrate-down: ## Roll back the most recent migration
	cd $(GATEWAY_DIR) && MONARCH_DATABASE_URL="$(DATABASE_URL)" MIGRATIONS_DIR="$(MIGRATIONS_DIR)" go run ./cmd/migrate down

run-api: ## Run the gateway on the host
	cd $(GATEWAY_DIR) && MONARCH_DATABASE_URL="$(DATABASE_URL)" go run ./cmd/gateway

run-worker: ## Run the background worker stub on the host
	cd $(GATEWAY_DIR) && MONARCH_DATABASE_URL="$(DATABASE_URL)" go run ./cmd/worker

run-web: ## Run the Vite development server
	cd $(WEB_DIR) && npm run dev

up: ## Build and start the full stack through Caddy
	docker compose up --build -d

down: ## Stop the stack
	docker compose down

logs: ## Follow stack logs
	docker compose logs -f --tail=100

ps: ## Show stack status
	docker compose ps

test: test-go test-web ## Run all tests

test-go: ## Run Go tests
	cd $(GATEWAY_DIR) && go test ./...

test-web: ## Type-check, test and build the web application
	cd $(WEB_DIR) && npm test && npm run typecheck && npm run build

test-e2e: ## Run Playwright E2E tests (stack must be running)
	cd $(WEB_DIR) && npm run test:e2e

smoke: ## Run API and security smoke checks (Docker Compose stack must be running)
	./tests/smoke/smoke.sh

backup: ## Back up PostgreSQL to backups/
	./scripts/backup.sh

lab-up: ## Start the lab-only Strix + Artex + Juice Shop stack
	docker compose --profile lab up -d --build
	docker compose -f compose.lab-artex.yaml --profile art-images pull
	docker compose -f compose.lab-artex.yaml up -d
	@echo "Lab: Juice Shop http://localhost:3001 | Artex http://localhost:8787 | Strix via Monarch Lab page"

lab-down: ## Stop the lab stack (including Artex)
	docker compose -f compose.lab-artex.yaml down
	docker compose --profile lab down

lab-logs: ## Follow lab logs (main lab services)
	docker compose --profile lab logs -f --tail=100

build: ## Build the web application and Go binaries
	cd $(WEB_DIR) && npm run build
	cd $(GATEWAY_DIR) && go build ./cmd/...

lint: ## Run Go vet and the frontend type-check
	cd $(GATEWAY_DIR) && go vet ./...
	cd $(WEB_DIR) && npm run typecheck

clean: ## Remove local build output
	rm -rf $(WEB_DIR)/dist $(WEB_DIR)/node_modules $(WEB_DIR)/test-results

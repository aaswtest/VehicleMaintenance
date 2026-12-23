.DEFAULT_GOAL := help
SHELL := /bin/bash

API_DIR := apps/api
SQLC    := $(shell go env GOPATH)/bin/sqlc

# Every target that talks to the database sources .env, so there is one place
# connection settings live rather than a second copy in the Makefile.
define with_env
set -a; [ -f .env ] && . ./.env; set +a;
endef

.PHONY: help
help: ## Show this help
	@grep -hE '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

# --- setup ---

.PHONY: setup
setup: .env node_modules ## Install everything needed to run locally
	@echo "Installing sqlc (code generation)…"
	@command -v $(SQLC) >/dev/null || go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	@cd $(API_DIR) && go mod download
	@echo "Ready. Next: make up && make migrate && make dev"

.env: ## Create .env from the example
	@set -eu; umask 077; \
	db=$$(openssl rand -hex 24); jwt=$$(openssl rand -hex 48); storage=$$(openssl rand -hex 24); \
	temp=$$(mktemp .env.XXXXXX); trap 'rm -f "$$temp"' EXIT; \
	sed -e "s|^GARAGE_DB_PASSWORD=.*|GARAGE_DB_PASSWORD=$$db|" \
	    -e "s|^GARAGE_DATABASE_URL=.*|GARAGE_DATABASE_URL=postgres://garage:$$db@localhost:5433/garage?sslmode=disable|" \
	    -e "s|^GARAGE_JWT_SECRET=.*|GARAGE_JWT_SECRET=$$jwt|" \
	    -e "s|^GARAGE_S3_SECRET_ACCESS_KEY=.*|GARAGE_S3_SECRET_ACCESS_KEY=$$storage|" .env.example > "$$temp"; \
	ln "$$temp" .env

node_modules:
	pnpm install

# --- infrastructure ---

.PHONY: up
up: ## Start Postgres and minio
	docker compose up -d
	@echo "Postgres on :5433, minio on :9000 (console :9001)"

.PHONY: down
down: ## Stop the containers
	docker compose down

.PHONY: reset-db
reset-db: ## Destroy and recreate the database volume
	docker compose down -v
	docker compose up -d postgres minio
	@sleep 4
	@$(MAKE) migrate

# --- database ---

.PHONY: migrate
migrate: ## Apply pending migrations
	@$(call with_env) cd $(API_DIR) && go run ./cmd/garage migrate up

.PHONY: migrate-status
migrate-status: ## Show migration status
	@$(call with_env) cd $(API_DIR) && go run ./cmd/garage migrate status

.PHONY: migrate-down
migrate-down: ## Roll back the most recent migration
	@$(call with_env) cd $(API_DIR) && go run ./cmd/garage migrate down

.PHONY: psql
psql: ## Open a psql shell on the dev database
	docker exec -it garage-logbook-postgres-1 psql -U garage -d garage

# --- code generation ---

.PHONY: generate
generate: ## Regenerate the type-safe query layer from SQL
	cd $(API_DIR) && $(SQLC) generate

# --- running ---

.PHONY: dev
dev: ## Run the API and the web app together
	@$(call with_env) \
	trap 'kill 0' EXIT INT TERM; \
	(cd $(API_DIR) && go run ./cmd/garage api) & \
	(cd apps/web && pnpm dev) & \
	wait

.PHONY: api
api: ## Run just the API
	@$(call with_env) cd $(API_DIR) && go run ./cmd/garage api

.PHONY: worker
worker: ## Run the background job pool
	@$(call with_env) cd $(API_DIR) && go run ./cmd/garage worker

.PHONY: web
web: ## Run just the web app
	cd apps/web && pnpm dev

.PHONY: lan
lan: ## Run both halves for testing from other devices on your home network
	@$(call with_env) \
	ip=$$(ipconfig getifaddr en0 2>/dev/null || ipconfig getifaddr en1 2>/dev/null); \
	if [ -z "$$ip" ]; then echo "Could not find a network address — are you on Wi-Fi?"; exit 1; fi; \
	export GARAGE_WEB_ORIGIN="http://$$ip:3000"; \
	export GARAGE_HTTP_ADDR=":8081"; \
	export GARAGE_DEV_ORIGINS="$$ip"; \
	echo ""; \
	echo "  Open on another machine:  http://$$ip:3000"; \
	echo "  API:                      http://$$ip:8081"; \
	echo ""; \
	trap 'kill 0' EXIT INT TERM; \
	(cd $(API_DIR) && go run ./cmd/garage api) & \
	(cd apps/web && pnpm dev) & \
	wait

.PHONY: admin
admin: ## Operator commands, e.g. make admin ARGS="list"
	@$(call with_env) cd $(API_DIR) && go run ./cmd/garage admin $(ARGS)

# --- quality ---

.PHONY: test
test: test-api test-core test-web ## Run every unit test

.PHONY: test-api
test-api: ## Run the Go tests
	cd $(API_DIR) && go test ./...

.PHONY: test-web
test-web: ## Run the web security tests
	cd apps/web && node --test --experimental-strip-types src/lib/*.test.ts

.PHONY: test-core
test-core: ## Run the shared TypeScript tests
	cd packages/core && node --test --experimental-strip-types src/units.test.ts

.PHONY: smoke
smoke: ## End-to-end check against a running API
	./scripts/smoke.sh

.PHONY: smoke-web
smoke-web: ## End-to-end check against a running web app
	./scripts/web-smoke.sh

.PHONY: check
check: ## Build, vet and typecheck everything
	cd $(API_DIR) && go build ./... && go vet ./...
	cd apps/web && pnpm typecheck
	cd packages/core && pnpm typecheck

.PHONY: build
build: ## Production build of both halves
	cd $(API_DIR) && go build -o bin/garage ./cmd/garage
	cd apps/web && pnpm build

.PHONY: fmt
fmt: ## Format Go source
	cd $(API_DIR) && gofmt -w ./cmd ./internal

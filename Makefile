-include .env
export

MIGRATIONS_DIR := db/migrations
# Only migrate-create needs the goose CLI: up/down/status go through the app
# binary (migrations are embedded), exactly like in production.
GOOSE := GOOSE_DRIVER=postgres GOOSE_DBSTRING="$(DB_URL)" GOOSE_MIGRATION_DIR=$(MIGRATIONS_DIR) goose

.PHONY: help up down logs dev run build test test-unit vet lint vuln check fmt sqlc sqlc-check migrate-up migrate-down migrate-status migrate-create tools

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-16s\033[0m %s\n", $$1, $$2}'

up: ## Start postgres and redis
	docker compose up -d --wait

down: ## Stop containers
	docker compose down

logs: ## Tail container logs
	docker compose logs -f

dev: ## Run with hot reload (air)
	air

run: ## Run the API locally
	go run ./cmd/api

build: ## Build binary into bin/
	go build -o bin/api ./cmd/api

test: ## All tests incl. integration against postgres (needs `make up`)
	TEST_DB_URL="$(DB_URL)" go test -race ./...

test-unit: ## Unit tests only (integration tests are skipped)
	go test -race ./...

vet: ## go vet
	go vet ./...

lint: ## golangci-lint (install: https://golangci-lint.run/docs/welcome/install/)
	golangci-lint run ./...

vuln: ## Report known vulnerabilities in dependencies and the stdlib
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

check: vet lint sqlc-check vuln test ## Everything CI runs

fmt: ## Format code and group imports (formatters in .golangci.yml: gofmt + goimports)
	golangci-lint fmt ./...

sqlc: ## Generate code from SQL
	sqlc generate

sqlc-check: ## Fail if generated sqlc code is out of date
	sqlc diff

migrate-up: ## Apply all migrations
	go run ./cmd/api migrate up

migrate-down: ## Roll back the last migration
	go run ./cmd/api migrate down

migrate-status: ## Show migration status
	go run ./cmd/api migrate status

migrate-create: ## Create migration: make migrate-create name=post_add_slug
	@test -n "$(name)" || (echo "usage: make migrate-create name=<module>_<change>" && exit 1)
	$(GOOSE) -s create $(name) sql

tools: ## Install goose and sqlc
	go install github.com/pressly/goose/v3/cmd/goose@latest
	go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest

# =============================================================================
# CBS Core Banking System — Makefile
# =============================================================================

.PHONY: help up down build test lint migrate seed logs clean fmt

BINARY=cbs-server
MODULE=github.com/cbs/core
DOCKER_COMPOSE=docker-compose

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

# ── Infrastructure ─────────────────────────────────────────────────────────
up: ## Start all infrastructure services
	$(DOCKER_COMPOSE) up -d
	@echo ""
	@echo "Services starting..."
	@echo "  CBS API:        http://localhost:8000"
	@echo "  Health check:   http://localhost:8000/health"
	@echo "  EventStoreDB:   http://localhost:2113"
	@echo "  Kafka UI:       http://localhost:8080"
	@echo "  PostgreSQL:     localhost:5432 (cbs/cbs_secret)"
	@echo "  Redis:          localhost:6379"

down: ## Stop all services
	$(DOCKER_COMPOSE) down

down-clean: ## Stop all services and remove volumes (DESTROYS ALL DATA)
	$(DOCKER_COMPOSE) down -v
	@echo "All volumes deleted."

logs: ## Follow CBS API logs
	$(DOCKER_COMPOSE) logs -f cbs-api

logs-all: ## Follow all service logs
	$(DOCKER_COMPOSE) logs -f

ps: ## Show running containers
	$(DOCKER_COMPOSE) ps

# ── Build ──────────────────────────────────────────────────────────────────
build: ## Build the CBS binary locally
	go build -o bin/$(BINARY) ./cmd/server
	@echo "Built: bin/$(BINARY)"

build-docker: ## Build the Docker image
	$(DOCKER_COMPOSE) build cbs-api

# ── Development ────────────────────────────────────────────────────────────
run: ## Run CBS locally (requires infra to be running)
	go run ./cmd/server

fmt: ## Format all Go code
	gofmt -w .
	@echo "Formatted."

lint: ## Run linter (requires golangci-lint)
	golangci-lint run ./...

vet: ## Run go vet
	go vet ./...

# ── Testing ────────────────────────────────────────────────────────────────
test: ## Run all unit tests
	go test -v -race ./...

test-short: ## Run tests excluding integration tests
	go test -v -short ./...

test-cover: ## Run tests with coverage report
	go test -v -race -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
	@echo "Coverage report: coverage.html"

# ── Database ───────────────────────────────────────────────────────────────
migrate: ## Run database migrations
	migrate -path ./migrations -database "postgres://cbs:cbs_secret@localhost:5432/cbs?sslmode=disable" up
	@echo "Migrations applied."

migrate-down: ## Roll back last migration
	migrate -path ./migrations -database "postgres://cbs:cbs_secret@localhost:5432/cbs?sslmode=disable" down 1

migrate-status: ## Show migration status
	migrate -path ./migrations -database "postgres://cbs:cbs_secret@localhost:5432/cbs?sslmode=disable" version

# ── Demo ───────────────────────────────────────────────────────────────────
seed: ## Seed demo data (customers, accounts, initial balances)
	go run ./scripts/seed/main.go
	@echo "Demo data seeded."

health: ## Check CBS API health
	curl -s http://localhost:8000/health | python3 -m json.tool

demo-reset: ## Reset demo data (wipe and reseed)
	@echo "Resetting demo data..."
	go run ./scripts/seed/main.go --reset
	@echo "Demo data reset."

# ── Tidy ───────────────────────────────────────────────────────────────────
deps: ## Download and tidy Go dependencies
	go mod download
	go mod tidy

clean: ## Remove build artifacts
	rm -rf bin/ coverage.out coverage.html
	@echo "Cleaned."

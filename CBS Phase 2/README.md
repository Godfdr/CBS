# CBS — Core Banking System

Enterprise-grade Core Banking System built in Go.

**Architecture:** Event Sourcing + CQRS + Modular Monolith  
**Stack:** Go · EventStoreDB · PostgreSQL · Redis · Kafka · OpenTelemetry · Docker Compose

---

## Quick Start

```bash
# 1. Clone and enter
git clone <repo-url> && cd cbs

# 2. Install dependencies
make deps

# 3. Start all infrastructure
make up

# 4. Verify everything is running
make health

# 5. Open admin interfaces
open http://localhost:8000/health   # CBS API health
open http://localhost:2113          # EventStoreDB Admin UI
open http://localhost:8080          # Kafka UI
```

## Commands

| Command | Description |
|---|---|
| `make up` | Start all services |
| `make down` | Stop all services |
| `make logs` | Follow CBS API logs |
| `make health` | Check API health |
| `make test` | Run all tests |
| `make seed` | Seed demo data |
| `make migrate` | Apply DB migrations |
| `make build` | Build binary locally |

## Service Ports

| Service | Port | URL |
|---|---|---|
| CBS API | 8000 | http://localhost:8000 |
| EventStoreDB | 2113 | http://localhost:2113 |
| Kafka UI | 8080 | http://localhost:8080 |
| PostgreSQL | 5432 | localhost:5432 |
| Redis | 6379 | localhost:6379 |
| Kafka | 9092 | localhost:9092 |

## Project Structure

```
cbs/
├── cmd/server/          # Entry point
├── internal/
│   ├── identity/        # Customer / CIF bounded context
│   ├── accounts/        # Account management bounded context
│   ├── products/        # Product catalogue bounded context
│   ├── ledger/          # Double-entry ledger bounded context
│   ├── transactions/    # Transaction orchestration bounded context
│   ├── payments/        # Payment rails bounded context
│   └── shared/          # Shared kernel (domain, money, errors)
├── pkg/                 # Infrastructure packages (postgres, redis, kafka, etc.)
├── api/rest/            # HTTP handlers, middleware, router
├── config/              # Configuration loading
├── migrations/          # SQL migration files
└── scripts/             # Seed scripts, tooling
```

## Build Phases

See the Demo Phases Guide document for the full 8-phase build plan.

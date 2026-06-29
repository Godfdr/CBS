# CBS — Getting Started on Your Dev Machine

## Prerequisites
- Go 1.22+
- Docker & Docker Compose
- `migrate` CLI: `go install -tags 'postgres' github.com/golang-migrate/migrate/v4/cmd/migrate@latest`

## First-time setup

```bash
# 1. Download all Go dependencies
go mod download
go mod tidy

# 2. Start all infrastructure
make up

# 3. Wait ~30 seconds for EventStoreDB to fully initialise, then run migrations
make migrate

# 4. Verify everything is healthy
make health
# Expected: {"status":"ok","services":{"postgres":"up","redis":"up","eventstore":"up"}}

# 5. Open admin UIs
# EventStoreDB: http://localhost:2113
# Kafka UI:     http://localhost:8080
```

## Test the customer API (Phase 2)

```bash
# Create an individual customer
curl -s -X POST http://localhost:8000/api/v1/customers \
  -H "Content-Type: application/json" \
  -H "X-Idempotency-Key: test-emeka-001" \
  -d '{
    "customer_type": "INDIVIDUAL",
    "first_name": "Emeka",
    "last_name": "Okonkwo",
    "nationality": "NGA"
  }' | jq .

# Create a corporate customer
curl -s -X POST http://localhost:8000/api/v1/customers \
  -H "Content-Type: application/json" \
  -H "X-Idempotency-Key: test-stellar-001" \
  -d '{
    "customer_type": "CORPORATE",
    "company_name": "Stellar Foods Ltd",
    "registration_number": "RC-1234567"
  }' | jq .

# List all customers
curl -s http://localhost:8000/api/v1/customers | jq .

# Get customer by ID (replace {id} with UUID from create response)
curl -s http://localhost:8000/api/v1/customers/{id} | jq .

# Update KYC to Tier 2
curl -s -X PATCH http://localhost:8000/api/v1/customers/{id}/kyc \
  -H "Content-Type: application/json" \
  -d '{"kyc_status": "VERIFIED", "kyc_tier": 2}' | jq .

# Freeze customer
curl -s -X POST http://localhost:8000/api/v1/customers/{id}/freeze \
  -H "Content-Type: application/json" \
  -d '{"reason": "AML investigation"}' | jq .
```

## After each API call — verify in EventStoreDB
Open http://localhost:2113 → Streams → find `customer-{uuid}` → expand events

## Run tests
```bash
make test
```

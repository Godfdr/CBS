# =============================================================================
# CBS Core Banking System — Dockerfile
# Multi-stage build: builder → minimal runtime image
# =============================================================================

# ── Stage 1: Build ─────────────────────────────────────────────────────────
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git ca-certificates tzdata

WORKDIR /build

# Copy go.mod first for better layer caching
COPY go.mod go.sum ./
RUN go mod download

COPY . .

# Build with optimisations: strip debug info, disable CGO for a static binary
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build \
    -ldflags="-w -s -X main.version=$(git describe --tags --always --dirty 2>/dev/null || echo 'dev')" \
    -o /bin/cbs-server \
    ./cmd/server

# ── Stage 2: Runtime ────────────────────────────────────────────────────────
FROM scratch

# Copy timezone data and CA certs from builder
COPY --from=builder /usr/share/zoneinfo /usr/share/zoneinfo
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

# Copy the static binary
COPY --from=builder /bin/cbs-server /cbs-server

EXPOSE 8000

ENTRYPOINT ["/cbs-server"]

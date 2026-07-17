// Package audit provides structured, immutable audit logging for the CBS.
// Every state-changing API call is recorded with caller identity, action,
// resource, before/after state, and outcome.
// Audit logs are append-only — never updated or deleted.
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/cbs/core/pkg/auth"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// Entry is a single audit log record.
type Entry struct {
	ID           uuid.UUID       `json:"id"`
	CallerID     string          `json:"caller_id"`     // subject from JWT
	CallerRole   string          `json:"caller_role"`
	Action       string          `json:"action"`        // e.g. "CreateCustomer", "PostTransfer"
	ResourceType string          `json:"resource_type"` // e.g. "customer", "transaction"
	ResourceID   string          `json:"resource_id"`
	RequestID    string          `json:"request_id"`
	IPAddress    string          `json:"ip_address"`
	UserAgent    string          `json:"user_agent"`
	Outcome      string          `json:"outcome"`       // "success" | "failure"
	ErrorCode    string          `json:"error_code,omitempty"`
	Details      json.RawMessage `json:"details,omitempty"`
	OccurredAt   time.Time       `json:"occurred_at"`
}

// Logger writes audit entries to the PostgreSQL audit log table.
type Logger struct {
	db *postgres.Pool
}

func NewLogger(db *postgres.Pool) *Logger {
	return &Logger{db: db}
}

// Log records an audit entry. Non-fatal — errors are logged but not returned
// because audit failure must never block the business operation.
func (l *Logger) Log(ctx context.Context, entry Entry) {
	if entry.ID == uuid.Nil {
		entry.ID = uuid.New()
	}
	if entry.OccurredAt.IsZero() {
		entry.OccurredAt = time.Now().UTC()
	}

	details, _ := json.Marshal(entry.Details)
	_, err := l.db.Exec(ctx, `
		INSERT INTO audit.log (
			id, caller_id, caller_role, action, resource_type, resource_id,
			request_id, ip_address, user_agent, outcome, error_code, details, occurred_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)`,
		entry.ID, entry.CallerID, entry.CallerRole,
		entry.Action, entry.ResourceType, entry.ResourceID,
		entry.RequestID, entry.IPAddress, entry.UserAgent,
		entry.Outcome, entry.ErrorCode, details, entry.OccurredAt,
	)
	if err != nil {
		// Audit failure is logged but never propagates — operations must not be blocked by audit failures
		log.Error().Err(err).Str("action", entry.Action).Msg("audit: failed to write log entry")
	}
}

// FromRequest builds an Entry populated from an HTTP request context.
func FromRequest(r *http.Request, action, resourceType, resourceID, outcome string, details interface{}) Entry {
	entry := Entry{
		ID:           uuid.New(),
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Outcome:      outcome,
		IPAddress:    realIP(r),
		UserAgent:    r.Header.Get("User-Agent"),
		RequestID:    r.Header.Get("X-Request-ID"),
		OccurredAt:   time.Now().UTC(),
	}

	if claims, ok := auth.ClaimsFromContext(r.Context()); ok {
		entry.CallerID = claims.Subject
		entry.CallerRole = string(claims.Role)
	}

	if details != nil {
		if b, err := json.Marshal(details); err == nil {
			entry.Details = b
		}
	}

	return entry
}

// Middleware returns HTTP middleware that automatically logs every mutating request.
// GET/OPTIONS/HEAD are skipped — only state-changing operations are audited.
func Middleware(logger *Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodOptions || r.Method == http.MethodHead {
				next.ServeHTTP(w, r)
				return
			}

			rw := &responseCapture{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rw, r)

			outcome := "success"
			if rw.status >= 400 {
				outcome = "failure"
			}

			entry := FromRequest(r, fmt.Sprintf("%s %s", r.Method, r.URL.Path),
				"http_request", r.URL.Path, outcome,
				map[string]interface{}{
					"method":      r.Method,
					"path":        r.URL.Path,
					"status_code": rw.status,
				},
			)
			logger.Log(r.Context(), entry)
		})
	}
}

type responseCapture struct {
	http.ResponseWriter
	status int
}

func (rc *responseCapture) WriteHeader(status int) {
	rc.status = status
	rc.ResponseWriter.WriteHeader(status)
}

func realIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}
	if ip := r.Header.Get("X-Forwarded-For"); ip != "" {
		return ip
	}
	return r.RemoteAddr
}

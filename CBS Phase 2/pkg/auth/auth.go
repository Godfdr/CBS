// Package auth provides JWT-based authentication for the CBS API.
// Every API request must carry a signed JWT in the Authorization header.
// The token encodes the caller's identity, role, and tenant context.
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// Role controls what a caller is permitted to do.
//
// This models a real Nigerian commercial bank staff hierarchy. It is strictly
// internal — customers are never a role here. Customer-facing access is a
// separate mobile app with its own auth path, built later.
//
// Roles are not a linear hierarchy (a Teller and a Second Signatory have
// disjoint, not nested, capabilities), so authorization is capability-based
// via Registry (see rbac.go) rather than a single "minimum role" ordinal
// check like the old hasRole/RequireRole.
type Role string

const (
	RoleExecutive        Role = "executive"          // MD/CEO — full oversight, not a routine maker/checker
	RoleHeadOfOperations Role = "head_of_operations"  // oversees all branches, high approval ceiling
	RoleBranchManager    Role = "branch_manager"      // branch-level maker + checker up to a solo ceiling
	RoleSecondSignatory  Role = "second_signatory"    // dedicated checker for dual-authorization
	RoleTeller           Role = "teller"              // front desk — maker only, no approval rights
	RoleStaff            Role = "staff"               // general internal staff — read-mostly
	RoleSystem           Role = "system"              // internal service-to-service calls
)

// Claims holds the data embedded in a JWT token.
type Claims struct {
	Subject   string     `json:"sub"`            // caller UUID
	Role      Role       `json:"role"`
	BranchID  *uuid.UUID `json:"branch_id,omitempty"` // nil for bank-wide roles (executive, head_of_operations, system)
	IssuedAt  time.Time  `json:"iat"`
	ExpiresAt time.Time  `json:"exp"`
	JTI       string     `json:"jti"` // unique token ID (for revocation)
}

// contextKey is unexported to prevent collision with other packages.
type contextKey string

const claimsKey contextKey = "auth_claims"

// Config holds authentication configuration.
type Config struct {
	Secret          string        // HMAC-SHA256 signing secret — must be 32+ bytes in production
	TokenExpiry     time.Duration // how long tokens are valid
	SkipPaths       []string      // paths that bypass auth (e.g. /health)
}

// Middleware returns an HTTP middleware that validates JWT tokens.
// Unauthenticated requests are rejected with 401. Expired tokens are rejected with 401.
func Middleware(cfg Config) func(http.Handler) http.Handler {
	skipMap := make(map[string]bool, len(cfg.SkipPaths))
	for _, p := range cfg.SkipPaths {
		skipMap[p] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Skip auth for whitelisted paths
			if skipMap[r.URL.Path] {
				next.ServeHTTP(w, r)
				return
			}

			// Extract token from Authorization: Bearer <token>
			header := r.Header.Get("Authorization")
			if header == "" {
				writeAuthError(w, "missing Authorization header")
				return
			}

			parts := strings.SplitN(header, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
				writeAuthError(w, "Authorization header must be: Bearer <token>")
				return
			}

			claims, err := verifyToken(parts[1], cfg.Secret)
			if err != nil {
				log.Warn().Err(err).Str("path", r.URL.Path).Msg("auth: token verification failed")
				writeAuthError(w, err.Error())
				return
			}

			// Inject claims into request context
			ctx := context.WithValue(r.Context(), claimsKey, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// RequireCapability returns middleware that enforces a capability predicate
// (e.g. "can initiate", "can approve") against the caller's role, looked up
// in reg. Use the Can* helpers on Registry as the predicate.
func RequireCapability(reg *Registry, allowed func(RoleLimits) bool, what string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeAuthError(w, "no auth context — apply auth middleware first")
				return
			}
			limits, ok := reg.Get(claims.Role)
			if !ok || !allowed(limits) {
				writeForbiddenError(w, fmt.Sprintf("role %s is not permitted to %s", claims.Role, what))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RequireAnyRole returns middleware that only admits the exact roles listed.
func RequireAnyRole(roles ...Role) func(http.Handler) http.Handler {
	allowed := make(map[Role]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeAuthError(w, "no auth context — apply auth middleware first")
				return
			}
			if !allowed[claims.Role] {
				writeForbiddenError(w, fmt.Sprintf("caller role %s is not permitted for this route", claims.Role))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ClaimsFromContext retrieves the authenticated claims from a request context.
func ClaimsFromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(claimsKey).(*Claims)
	return c, ok
}

// GenerateToken creates a signed JWT token for the given subject, role, and
// branch. branchID is nil for bank-wide roles (executive, head_of_operations,
// system). Used by /auth/token endpoint and in tests.
func GenerateToken(subject string, role Role, branchID *uuid.UUID, secret string, expiry time.Duration) (string, error) {
	claims := Claims{
		Subject:   subject,
		Role:      role,
		BranchID:  branchID,
		IssuedAt:  time.Now().UTC(),
		ExpiresAt: time.Now().UTC().Add(expiry),
		JTI:       uuid.New().String(),
	}

	// Header
	headerJSON, _ := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	header := base64.RawURLEncoding.EncodeToString(headerJSON)

	// Payload
	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("auth: marshal claims: %w", err)
	}
	payload := base64.RawURLEncoding.EncodeToString(payloadJSON)

	// Signature
	signingInput := header + "." + payload
	sig := sign(signingInput, secret)

	return signingInput + "." + sig, nil
}

// VerifyToken validates a JWT token string and returns the embedded claims.
// Exported for callers that can't run through Middleware — e.g. the
// WebSocket handshake, where browsers can't set an Authorization header and
// the token instead arrives as a query parameter.
func VerifyToken(tokenStr, secret string) (*Claims, error) {
	return verifyToken(tokenStr, secret)
}

// verifyToken validates a JWT token string and returns the embedded claims.
func verifyToken(tokenStr, secret string) (*Claims, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("invalid token format")
	}

	// Verify signature
	signingInput := parts[0] + "." + parts[1]
	expectedSig := sign(signingInput, secret)
	if !hmac.Equal([]byte(parts[2]), []byte(expectedSig)) {
		return nil, fmt.Errorf("invalid token signature")
	}

	// Decode payload
	payloadJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("invalid token payload encoding")
	}

	var claims Claims
	if err := json.Unmarshal(payloadJSON, &claims); err != nil {
		return nil, fmt.Errorf("invalid token payload: %w", err)
	}

	// Check expiry
	if time.Now().UTC().After(claims.ExpiresAt) {
		return nil, fmt.Errorf("token expired at %s", claims.ExpiresAt.Format(time.RFC3339))
	}

	return &claims, nil
}

func sign(input, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(input))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func writeAuthError(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", "Bearer")
	w.WriteHeader(http.StatusUnauthorized)
	fmt.Fprintf(w, `{"error":"unauthorized","message":%q}`, msg)
}

func writeForbiddenError(w http.ResponseWriter, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	fmt.Fprintf(w, `{"error":"forbidden","message":%q}`, msg)
}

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
type Role string

const (
	RoleAdmin    Role = "admin"    // full system access
	RoleOperator Role = "operator" // transaction posting, account management
	RoleViewer   Role = "viewer"   // read-only access
	RoleSystem   Role = "system"   // internal service-to-service calls
)

// Claims holds the data embedded in a JWT token.
type Claims struct {
	Subject   string    `json:"sub"`            // caller UUID
	Role      Role      `json:"role"`
	IssuedAt  time.Time `json:"iat"`
	ExpiresAt time.Time `json:"exp"`
	JTI       string    `json:"jti"` // unique token ID (for revocation)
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

// RequireRole returns middleware that enforces a minimum role on a route.
func RequireRole(required Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := ClaimsFromContext(r.Context())
			if !ok {
				writeAuthError(w, "no auth context — apply auth middleware first")
				return
			}
			if !hasRole(claims.Role, required) {
				writeForbiddenError(w, fmt.Sprintf("role %s is required, caller has %s", required, claims.Role))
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

// GenerateToken creates a signed JWT token for the given subject and role.
// Used by /auth/token endpoint and in tests.
func GenerateToken(subject string, role Role, secret string, expiry time.Duration) (string, error) {
	claims := Claims{
		Subject:   subject,
		Role:      role,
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

// hasRole returns true if the caller's role is >= the required role.
// Role hierarchy: system > admin > operator > viewer
func hasRole(have, need Role) bool {
	order := map[Role]int{
		RoleViewer: 1, RoleOperator: 2, RoleAdmin: 3, RoleSystem: 4,
	}
	return order[have] >= order[need]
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

package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
)

// TokenHandler handles POST /auth/token — issues JWT tokens to authenticated callers.
type TokenHandler struct {
	db     *postgres.Pool
	secret string
	expiry time.Duration
}

func NewTokenHandler(db *postgres.Pool, secret string, expiry time.Duration) *TokenHandler {
	return &TokenHandler{db: db, secret: secret, expiry: expiry}
}

type tokenRequest struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

type tokenResponse struct {
	AccessToken string     `json:"access_token"`
	TokenType   string     `json:"token_type"`
	ExpiresAt   time.Time  `json:"expires_at"`
	Role        string     `json:"role"`
	BranchID    *uuid.UUID `json:"branch_id,omitempty"`
}

// ServeHTTP handles POST /auth/token.
func (h *TokenHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var req tokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid_request"}`, http.StatusBadRequest)
		return
	}

	subject, role, branchID, err := h.validateCredentials(r.Context(), req.ClientID, req.ClientSecret)
	if err != nil {
		writeAuthError(w, "invalid client credentials")
		return
	}

	token, err := GenerateToken(subject, role, branchID, h.secret, h.expiry)
	if err != nil {
		http.Error(w, `{"error":"token_generation_failed"}`, http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(tokenResponse{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresAt:   time.Now().UTC().Add(h.expiry),
		Role:        string(role),
		BranchID:    branchID,
	})
}

// validateCredentials checks client credentials against the api_clients table.
// Returns (subject, role, branchID, error).
func (h *TokenHandler) validateCredentials(ctx context.Context, clientID, clientSecret string) (string, Role, *uuid.UUID, error) {
	if clientID == "" || clientSecret == "" {
		return "", "", nil, fmt.Errorf("client_id and client_secret are required")
	}

	// In production: hash the secret before storing and use constant-time comparison.
	// This is a demo-grade implementation.
	var id uuid.UUID
	var role string
	var branchID *uuid.UUID
	err := h.db.QueryRow(ctx, `
		SELECT id, role, branch_id FROM auth.api_clients
		WHERE client_id = $1 AND client_secret_hash = crypt($2, client_secret_hash)
		AND is_active = true`,
		clientID, clientSecret,
	).Scan(&id, &role, &branchID)
	if err != nil {
		return "", "", nil, fmt.Errorf("invalid credentials")
	}

	return id.String(), Role(role), branchID, nil
}

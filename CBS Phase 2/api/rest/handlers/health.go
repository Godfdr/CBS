// Package handlers contains all HTTP request handlers.
package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// HealthChecker is the interface any infrastructure component must implement
// to participate in the health check.
type HealthChecker interface {
	HealthCheck(ctx context.Context) error
}

// HealthHandler handles GET /health — returns status of all infrastructure services.
type HealthHandler struct {
	checkers map[string]HealthChecker
}

// NewHealthHandler creates a HealthHandler with the given service checkers.
func NewHealthHandler(checkers map[string]HealthChecker) *HealthHandler {
	return &HealthHandler{checkers: checkers}
}

type healthResponse struct {
	Status    string            `json:"status"`              // "ok" | "degraded" | "error"
	Services  map[string]string `json:"services"`            // service → "up" | "down"
	Timestamp time.Time         `json:"timestamp"`
	Version   string            `json:"version"`
}

// ServeHTTP handles GET /health.
func (h *HealthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	services := make(map[string]string, len(h.checkers))
	allUp := true

	for name, checker := range h.checkers {
		if err := checker.HealthCheck(ctx); err != nil {
			services[name] = "down"
			allUp = false
		} else {
			services[name] = "up"
		}
	}

	status := "ok"
	httpStatus := http.StatusOK
	if !allUp {
		status = "degraded"
		httpStatus = http.StatusServiceUnavailable
	}

	resp := healthResponse{
		Status:    status,
		Services:  services,
		Timestamp: time.Now().UTC(),
		Version:   "1.0.0",
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(httpStatus)
	json.NewEncoder(w).Encode(resp) //nolint:errcheck
}

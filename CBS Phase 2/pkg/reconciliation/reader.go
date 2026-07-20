// Package reconciliation provides read access to reconciliation run history.
// The reconciliation.Job (see reconciliation.go) writes runs; this file adds
// the read-side query and HTTP handler so the dashboard can display them.
package reconciliation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
)

// Run is the read model for a single reconciliation run.
type Run struct {
	ID               uuid.UUID  `json:"id"`
	RunType          string     `json:"run_type"`
	Status           string     `json:"status"`
	TotalDebitsKobo  *int64     `json:"total_debits_kobo,omitempty"`
	TotalCreditsKobo *int64     `json:"total_credits_kobo,omitempty"`
	DifferenceKobo   *int64     `json:"difference_kobo,omitempty"`
	Discrepancies    []byte     `json:"discrepancies,omitempty"`
	StartedAt        time.Time  `json:"started_at"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	DurationMs       *int       `json:"duration_ms,omitempty"`
	Notes            *string    `json:"notes,omitempty"`
}

// Reader provides read access to reconciliation run history.
type Reader struct {
	db *postgres.Pool
}

func NewReader(db *postgres.Pool) *Reader {
	return &Reader{db: db}
}

// List returns the most recent reconciliation runs, newest first.
func (r *Reader) List(ctx context.Context, runType string, limit int) ([]*Run, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := `
		SELECT id, run_type, status, total_debits_kobo, total_credits_kobo,
		       difference_kobo, discrepancies, started_at, completed_at, duration_ms, notes
		FROM reconciliation.runs
		WHERE ($1 = '' OR run_type = $1)
		ORDER BY started_at DESC
		LIMIT $2`

	rows, err := r.db.Query(ctx, query, runType, limit)
	if err != nil {
		return nil, fmt.Errorf("reconciliation reader: list: %w", err)
	}
	defer rows.Close()

	var runs []*Run
	for rows.Next() {
		var run Run
		if err := rows.Scan(
			&run.ID, &run.RunType, &run.Status,
			&run.TotalDebitsKobo, &run.TotalCreditsKobo, &run.DifferenceKobo,
			&run.Discrepancies, &run.StartedAt, &run.CompletedAt, &run.DurationMs, &run.Notes,
		); err != nil {
			return nil, fmt.Errorf("reconciliation reader: scan: %w", err)
		}
		runs = append(runs, &run)
	}
	return runs, nil
}

// LatestByType returns the most recent run of each type.
func (r *Reader) LatestByType(ctx context.Context) (map[string]*Run, error) {
	query := `
		SELECT DISTINCT ON (run_type)
		       id, run_type, status, total_debits_kobo, total_credits_kobo,
		       difference_kobo, discrepancies, started_at, completed_at, duration_ms, notes
		FROM reconciliation.runs
		ORDER BY run_type, started_at DESC`

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("reconciliation reader: latest by type: %w", err)
	}
	defer rows.Close()

	result := make(map[string]*Run)
	for rows.Next() {
		var run Run
		if err := rows.Scan(
			&run.ID, &run.RunType, &run.Status,
			&run.TotalDebitsKobo, &run.TotalCreditsKobo, &run.DifferenceKobo,
			&run.Discrepancies, &run.StartedAt, &run.CompletedAt, &run.DurationMs, &run.Notes,
		); err != nil {
			return nil, fmt.Errorf("reconciliation reader: scan: %w", err)
		}
		result[run.RunType] = &run
	}
	return result, nil
}

// ── HTTP Handler ──────────────────────────────────────────────────────────────

// Handler exposes reconciliation run history over HTTP.
type Handler struct {
	reader *Reader
}

func NewHandler(reader *Reader) *Handler {
	return &Handler{reader: reader}
}

// ListRuns handles GET /api/v1/reconciliation/runs
func (h *Handler) ListRuns(w http.ResponseWriter, r *http.Request) {
	runType := r.URL.Query().Get("type")
	runs, err := h.reader.List(r.Context(), runType, 20)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": runs})
}

// Summary handles GET /api/v1/reconciliation/summary — latest run of each type.
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	latest, err := h.reader.LatestByType(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, latest)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body) //nolint:errcheck
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"error": code, "message": message})
}

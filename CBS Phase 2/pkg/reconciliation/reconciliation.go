// Package reconciliation provides automated ledger health checks.
// Runs on a schedule to detect drift and verify the trial balance invariant.
package reconciliation

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// Job runs scheduled reconciliation checks.
type Job struct {
	db       *postgres.Pool
	interval time.Duration
}

// NewJob creates a new reconciliation job.
func NewJob(db *postgres.Pool, interval time.Duration) *Job {
	return &Job{db: db, interval: interval}
}

// Run starts the reconciliation loop. Call in a goroutine.
func (j *Job) Run(ctx context.Context) {
	log.Info().Dur("interval", j.interval).Msg("reconciliation: job started")
	j.runAll(ctx) // immediate check on startup

	ticker := time.NewTicker(j.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Info().Msg("reconciliation: job stopped")
			return
		case <-ticker.C:
			j.runAll(ctx)
		}
	}
}

func (j *Job) runAll(ctx context.Context) {
	j.checkTrialBalance(ctx)
	j.checkStaleEntries(ctx)
}

// checkTrialBalance verifies total debits == total credits across all settled entries.
// A non-zero difference is a critical system error — money has appeared or disappeared.
func (j *Job) checkTrialBalance(ctx context.Context) {
	runID := uuid.New()
	startedAt := time.Now().UTC()

	_, _ = j.db.Exec(ctx,
		`INSERT INTO reconciliation.runs (id, run_type, status, started_at) VALUES ($1, 'TRIAL_BALANCE', 'RUNNING', $2)`,
		runID, startedAt,
	)

	var totalDebits, totalCredits int64
	err := j.db.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN direction = 'DEBIT'  THEN amount_kobo ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN direction = 'CREDIT' THEN amount_kobo ELSE 0 END), 0)
		FROM ledger.entries WHERE status = 'SETTLED'`,
	).Scan(&totalDebits, &totalCredits)

	if err != nil {
		j.failRun(ctx, runID, fmt.Sprintf("query error: %v", err))
		return
	}

	difference := totalDebits - totalCredits
	completedAt := time.Now().UTC()
	status := "PASSED"

	if difference != 0 {
		status = "FAILED"
		log.Error().
			Int64("total_debits_kobo", totalDebits).
			Int64("total_credits_kobo", totalCredits).
			Int64("difference_kobo", difference).
			Msg("CRITICAL: TRIAL BALANCE MISMATCH — LEDGER IS UNBALANCED")
	} else {
		log.Info().
			Int64("total_debits_kobo", totalDebits).
			Msg("reconciliation: trial balance PASSED — difference = 0")
	}

	_, _ = j.db.Exec(ctx, `
		UPDATE reconciliation.runs
		SET status=$1, total_debits_kobo=$2, total_credits_kobo=$3,
		    difference_kobo=$4, completed_at=$5, duration_ms=$6
		WHERE id=$7`,
		status, totalDebits, totalCredits, difference, completedAt,
		int(completedAt.Sub(startedAt).Milliseconds()), runID,
	)
}

// checkStaleEntries finds PENDING entries older than 5 minutes — indicates a stuck transaction.
// Reversal audit-trail entries (is_reversal = true) are excluded: they are
// intentionally left PENDING forever, since the reversed original entries
// (not the reversal pair) are what actually corrects the balance.
func (j *Job) checkStaleEntries(ctx context.Context) {
	runID := uuid.New()
	startedAt := time.Now().UTC()

	_, _ = j.db.Exec(ctx,
		`INSERT INTO reconciliation.runs (id, run_type, status, started_at) VALUES ($1, 'ENTRY_SETTLEMENT', 'RUNNING', $2)`,
		runID, startedAt,
	)

	type staleEntry struct {
		ID            string  `json:"id"`
		TransactionID string  `json:"transaction_id"`
		AmountKobo    int64   `json:"amount_kobo"`
		AgeMinutes    float64 `json:"age_minutes"`
	}

	rows, err := j.db.Query(ctx, `
		SELECT id::text, transaction_id::text, amount_kobo,
		       EXTRACT(EPOCH FROM (NOW() - posting_date)) / 60
		FROM ledger.entries
		WHERE status = 'PENDING' AND is_reversal = false
		  AND posting_date < NOW() - INTERVAL '5 minutes'
		ORDER BY posting_date ASC LIMIT 100`)

	if err != nil {
		j.failRun(ctx, runID, fmt.Sprintf("query error: %v", err))
		return
	}
	defer rows.Close()

	var stale []staleEntry
	for rows.Next() {
		var e staleEntry
		if err := rows.Scan(&e.ID, &e.TransactionID, &e.AmountKobo, &e.AgeMinutes); err == nil {
			stale = append(stale, e)
		}
	}
	rows.Close()

	completedAt := time.Now().UTC()
	status := "PASSED"
	if len(stale) > 0 {
		status = "FAILED"
		log.Warn().Int("count", len(stale)).Msg("reconciliation: stale PENDING entries found")
	} else {
		log.Info().Msg("reconciliation: stale entry check PASSED")
	}

	discJSON, _ := json.Marshal(stale)
	_, _ = j.db.Exec(ctx, `
		UPDATE reconciliation.runs
		SET status=$1, discrepancies=$2, completed_at=$3, duration_ms=$4
		WHERE id=$5`,
		status, discJSON, completedAt,
		int(completedAt.Sub(startedAt).Milliseconds()), runID,
	)
}

func (j *Job) failRun(ctx context.Context, runID uuid.UUID, reason string) {
	_, _ = j.db.Exec(ctx,
		`UPDATE reconciliation.runs SET status='ERROR', notes=$1, completed_at=NOW() WHERE id=$2`,
		reason, runID,
	)
	log.Error().Str("run_id", runID.String()).Str("reason", reason).Msg("reconciliation: run error")
}

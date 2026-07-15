// Package projections handles writing PostgreSQL read models from ledger domain events.
// Projections are rebuilt by replaying events — they are always reconstructable.
package projections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cbs/core/internal/ledger/aggregate"
	cbserrors "github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EntryProjection writes and updates the ledger.entries read model.
type EntryProjection struct {
	db *postgres.Pool
}

func NewEntryProjection(db *postgres.Pool) *EntryProjection {
	return &EntryProjection{db: db}
}

// OnEntryPosted handles EntryPosted — inserts a new row.
func (p *EntryProjection) OnEntryPosted(ctx context.Context, e aggregate.EntryPosted) error {
	entry := e.Entry
	query := `
		INSERT INTO ledger.entries (
			id, transaction_id, account_id,
			direction, amount_kobo, currency,
			value_date, posting_date,
			status,
			is_reversal, reversal_of,
			description, reference, entry_code,
			posted_by, event_id, created_at
		) VALUES (
			$1, $2, $3,
			$4, $5, $6,
			$7, $8,
			$9,
			$10, $11,
			$12, $13, $14,
			$15, $16, $17
		)
		ON CONFLICT (id) DO NOTHING`

	_, err := p.db.Exec(ctx, query,
		entry.ID(),
		entry.TransactionID,
		entry.AccountID,
		string(entry.Direction),
		entry.Amount.Kobo(),
		string(entry.Amount.Currency()),
		entry.ValueDate,
		entry.PostingDate,
		string(entry.Status),
		entry.IsReversal,
		entry.ReversalOf,
		nullableStr(entry.Description),
		nullableStr(entry.Reference),
		nullableStr(entry.EntryCode),
		entry.PostedBy,
		entry.EventID,
		e.OccurredAt,
	)
	if err != nil {
		return fmt.Errorf("entry projection: on posted: %w", err)
	}
	return nil
}

// OnEntrySettled handles EntrySettled — marks the entry SETTLED.
func (p *EntryProjection) OnEntrySettled(ctx context.Context, e aggregate.EntrySettled_) error {
	query := `
		UPDATE ledger.entries
		SET status = 'SETTLED', settled_at = $1
		WHERE id = $2`

	_, err := p.db.Exec(ctx, query, e.OccurredAt, e.AggID)
	if err != nil {
		return fmt.Errorf("entry projection: on settled: %w", err)
	}
	return nil
}

// OnEntryReversed handles EntryReversed — marks the entry REVERSED.
func (p *EntryProjection) OnEntryReversed(ctx context.Context, e aggregate.EntryReversed_) error {
	query := `
		UPDATE ledger.entries
		SET status = 'REVERSED'
		WHERE id = $1`

	_, err := p.db.Exec(ctx, query, e.AggID)
	if err != nil {
		return fmt.Errorf("entry projection: on reversed: %w", err)
	}
	return nil
}

// ── Read queries (projection → HTTP response) ──────────────────────────────

// EntryReadModel is the PostgreSQL read model for a ledger entry.
type EntryReadModel struct {
	ID            uuid.UUID  `json:"id"`
	TransactionID uuid.UUID  `json:"transaction_id"`
	AccountID     uuid.UUID  `json:"account_id"`
	Direction     string     `json:"direction"`
	AmountKobo    int64      `json:"amount_kobo"`
	Currency      string     `json:"currency"`
	ValueDate     time.Time  `json:"value_date"`
	PostingDate   time.Time  `json:"posting_date"`
	Status        string     `json:"status"`
	IsReversal    bool       `json:"is_reversal"`
	ReversalOf    *uuid.UUID `json:"reversal_of,omitempty"`
	Description   *string    `json:"description,omitempty"`
	Reference     *string    `json:"reference,omitempty"`
	EntryCode     *string    `json:"entry_code,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
}

// FindByID retrieves a ledger entry read model from PostgreSQL.
func (p *EntryProjection) FindByID(ctx context.Context, id uuid.UUID) (*EntryReadModel, error) {
	query := `
		SELECT id, transaction_id, account_id,
		       direction, amount_kobo, currency,
		       value_date, posting_date, status,
		       is_reversal, reversal_of,
		       description, reference, entry_code, created_at
		FROM ledger.entries
		WHERE id = $1`

	row := p.db.QueryRow(ctx, query, id)
	var m EntryReadModel
	err := row.Scan(
		&m.ID, &m.TransactionID, &m.AccountID,
		&m.Direction, &m.AmountKobo, &m.Currency,
		&m.ValueDate, &m.PostingDate, &m.Status,
		&m.IsReversal, &m.ReversalOf,
		&m.Description, &m.Reference, &m.EntryCode, &m.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, cbserrors.New(cbserrors.CodeNotFound, fmt.Sprintf("entry %s not found", id))
		}
		return nil, fmt.Errorf("entry projection: find by id: %w", err)
	}
	return &m, nil
}

// ListByAccount retrieves ledger entries for a given account, most recent first.
func (p *EntryProjection) ListByAccount(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*EntryReadModel, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	query := `
		SELECT id, transaction_id, account_id,
		       direction, amount_kobo, currency,
		       value_date, posting_date, status,
		       is_reversal, reversal_of,
		       description, reference, entry_code, created_at
		FROM ledger.entries
		WHERE account_id = $1
		ORDER BY posting_date DESC
		LIMIT $2 OFFSET $3`

	rows, err := p.db.Query(ctx, query, accountID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("entry projection: list by account: %w", err)
	}
	defer rows.Close()

	var entries []*EntryReadModel
	for rows.Next() {
		var m EntryReadModel
		if err := rows.Scan(
			&m.ID, &m.TransactionID, &m.AccountID,
			&m.Direction, &m.AmountKobo, &m.Currency,
			&m.ValueDate, &m.PostingDate, &m.Status,
			&m.IsReversal, &m.ReversalOf,
			&m.Description, &m.Reference, &m.EntryCode, &m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("entry projection: scan: %w", err)
		}
		entries = append(entries, &m)
	}
	return entries, nil
}

// ListByTransaction retrieves all ledger entries sharing a transaction ID.
func (p *EntryProjection) ListByTransaction(ctx context.Context, transactionID uuid.UUID) ([]*EntryReadModel, error) {
	query := `
		SELECT id, transaction_id, account_id,
		       direction, amount_kobo, currency,
		       value_date, posting_date, status,
		       is_reversal, reversal_of,
		       description, reference, entry_code, created_at
		FROM ledger.entries
		WHERE transaction_id = $1
		ORDER BY created_at ASC`

	rows, err := p.db.Query(ctx, query, transactionID)
	if err != nil {
		return nil, fmt.Errorf("entry projection: list by transaction: %w", err)
	}
	defer rows.Close()

	var entries []*EntryReadModel
	for rows.Next() {
		var m EntryReadModel
		if err := rows.Scan(
			&m.ID, &m.TransactionID, &m.AccountID,
			&m.Direction, &m.AmountKobo, &m.Currency,
			&m.ValueDate, &m.PostingDate, &m.Status,
			&m.IsReversal, &m.ReversalOf,
			&m.Description, &m.Reference, &m.EntryCode, &m.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("entry projection: scan: %w", err)
		}
		entries = append(entries, &m)
	}
	return entries, nil
}

// TrialBalanceRow is one row of the trial balance report.
type TrialBalanceRow struct {
	AccountID    uuid.UUID `json:"account_id"`
	AccountNo    string    `json:"account_number"`
	AccountType  string    `json:"account_type"`
	Currency     string    `json:"currency"`
	EntryCount   int64     `json:"entry_count"`
	BalanceKobo  int64     `json:"balance_kobo"`
	NaturalKobo  int64     `json:"natural_balance_kobo"`
}

// TrialBalance reads the ledger.account_balances view — the single correct
// source for account balances (never a stored/denormalised column).
func (p *EntryProjection) TrialBalance(ctx context.Context) ([]*TrialBalanceRow, error) {
	query := `
		SELECT account_id, account_number, account_type, currency,
		       entry_count, balance_kobo, natural_balance_kobo
		FROM ledger.account_balances
		ORDER BY account_number`

	rows, err := p.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("entry projection: trial balance: %w", err)
	}
	defer rows.Close()

	var out []*TrialBalanceRow
	for rows.Next() {
		var r TrialBalanceRow
		if err := rows.Scan(
			&r.AccountID, &r.AccountNo, &r.AccountType, &r.Currency,
			&r.EntryCount, &r.BalanceKobo, &r.NaturalKobo,
		); err != nil {
			return nil, fmt.Errorf("entry projection: trial balance scan: %w", err)
		}
		out = append(out, &r)
	}
	return out, nil
}

// TrialBalanceSummary is the system-wide double-entry invariant check: total
// debits must always equal total credits. is_balanced == false means a
// critical bug — some entry broke the balanced debit/credit invariant.
type TrialBalanceSummary struct {
	TotalDebitsKobo  int64 `json:"total_debits_kobo"`
	TotalCreditsKobo int64 `json:"total_credits_kobo"`
	DifferenceKobo   int64 `json:"difference_kobo"`
	IsBalanced       bool  `json:"is_balanced"`
	TotalEntries     int64 `json:"total_entries"`
}

// TrialBalanceCheck reads the ledger.trial_balance view — the actual
// system-wide trial balance invariant (not to be confused with the
// per-account TrialBalanceRow listing above, which is account_balances).
func (p *EntryProjection) TrialBalanceCheck(ctx context.Context) (*TrialBalanceSummary, error) {
	query := `
		SELECT total_debits_kobo, total_credits_kobo, difference_kobo, is_balanced, total_entries
		FROM ledger.trial_balance`

	var s TrialBalanceSummary
	err := p.db.QueryRow(ctx, query).Scan(
		&s.TotalDebitsKobo, &s.TotalCreditsKobo, &s.DifferenceKobo, &s.IsBalanced, &s.TotalEntries,
	)
	if err != nil {
		return nil, fmt.Errorf("entry projection: trial balance check: %w", err)
	}
	return &s, nil
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

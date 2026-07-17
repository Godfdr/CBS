package projections

import (
	"context"
	"fmt"
	"time"

	"github.com/cbs/core/internal/transactions/aggregate"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
)

// TransactionProjection writes and updates the transactions.transactions read model.
type TransactionProjection struct {
	db *postgres.Pool
}

func NewTransactionProjection(db *postgres.Pool) *TransactionProjection {
	return &TransactionProjection{db: db}
}

// OnTransactionInitiated inserts the initial transaction record.
func (p *TransactionProjection) OnTransactionInitiated(ctx context.Context, txnID uuid.UUID, e aggregate.TransactionInitiated) error {
	streamID := fmt.Sprintf("transaction-%s", txnID.String())
	query := `
		INSERT INTO transactions.transactions (
			id, idempotency_key, transaction_type, channel,
			amount_kobo, currency,
			debit_account_id, credit_account_id,
			status, narration, reference,
			initiated_by, initiated_at,
			version, event_stream_id, last_event_id
		) VALUES (
			$1, $2, $3, $4,
			$5, $6,
			$7, $8,
			$9, $10, $11,
			$12, $13,
			$14, $15, $16
		)
		ON CONFLICT (id) DO NOTHING`

	_, err := p.db.Exec(ctx, query,
		txnID,
		e.IdempotencyKey,
		string(e.Type),
		string(e.Channel),
		e.AmountKobo,
		string(e.Currency),
		e.DebitAccountID,
		e.CreditAccountID,
		"PENDING",
		e.Narration,
		e.Reference,
		e.InitiatedBy,
		e.OccurredAt,
		1,
		streamID,
		uuid.New(),
	)
	if err != nil {
		return fmt.Errorf("transaction projection: on initiated: %w", err)
	}
	return nil
}

// OnTransactionSettled updates the transaction record to SETTLED.
func (p *TransactionProjection) OnTransactionSettled(ctx context.Context, txnID uuid.UUID, settledAt time.Time) error {
	query := `
		UPDATE transactions.transactions
		SET status       = 'SETTLED',
		    settled_at   = $1,
		    updated_at   = $1,
		    version      = version + 1,
		    last_event_id = $2
		WHERE id = $3`

	_, err := p.db.Exec(ctx, query, settledAt, uuid.New(), txnID)
	if err != nil {
		return fmt.Errorf("transaction projection: on settled: %w", err)
	}
	return nil
}

// OnTransactionFailed updates the transaction record to FAILED.
func (p *TransactionProjection) OnTransactionFailed(ctx context.Context, txnID uuid.UUID, reason, code string, failedAt time.Time) error {
	query := `
		UPDATE transactions.transactions
		SET status         = 'FAILED',
		    failure_reason = $1,
		    failure_code   = $2,
		    failed_at      = $3,
		    updated_at     = $3,
		    version        = version + 1,
		    last_event_id  = $4
		WHERE id = $5`

	_, err := p.db.Exec(ctx, query, reason, code, failedAt, uuid.New(), txnID)
	if err != nil {
		return fmt.Errorf("transaction projection: on failed: %w", err)
	}
	return nil
}

// ── Read queries ──────────────────────────────────────────────────────────────

// TransactionReadModel is the PostgreSQL read model for a transaction.
type TransactionReadModel struct {
	ID             uuid.UUID  `json:"id"`
	IdempotencyKey string     `json:"idempotency_key"`
	Type           string     `json:"type"`
	Channel        string     `json:"channel"`
	AmountKobo     int64      `json:"amount_kobo"`
	AmountNaira    float64    `json:"amount_naira"` // computed: kobo / 100
	Currency       string     `json:"currency"`
	DebitAccountID uuid.UUID  `json:"debit_account_id"`
	CreditAccountID uuid.UUID `json:"credit_account_id"`
	Status         string     `json:"status"`
	Narration      string     `json:"narration"`
	Reference      string     `json:"reference,omitempty"`
	FailureReason  *string    `json:"failure_reason,omitempty"`
	FailureCode    *string    `json:"failure_code,omitempty"`
	InitiatedAt    time.Time  `json:"initiated_at"`
	SettledAt      *time.Time `json:"settled_at,omitempty"`
	FailedAt       *time.Time `json:"failed_at,omitempty"`
	Version        int64      `json:"version"`
}

// FindByID retrieves a transaction read model from PostgreSQL.
func (p *TransactionProjection) FindByID(ctx context.Context, id uuid.UUID) (*TransactionReadModel, error) {
	query := `
		SELECT id, idempotency_key, transaction_type, channel,
		       amount_kobo, amount_kobo::float / 100 as amount_naira, currency,
		       debit_account_id, credit_account_id,
		       status, narration, COALESCE(reference, ''),
		       failure_reason, failure_code,
		       initiated_at, settled_at, failed_at, version
		FROM transactions.transactions
		WHERE id = $1`

	row := p.db.QueryRow(ctx, query, id)
	var m TransactionReadModel
	err := row.Scan(
		&m.ID, &m.IdempotencyKey, &m.Type, &m.Channel,
		&m.AmountKobo, &m.AmountNaira, &m.Currency,
		&m.DebitAccountID, &m.CreditAccountID,
		&m.Status, &m.Narration, &m.Reference,
		&m.FailureReason, &m.FailureCode,
		&m.InitiatedAt, &m.SettledAt, &m.FailedAt, &m.Version,
	)
	if err != nil {
		return nil, fmt.Errorf("transaction projection: find by id %s: %w", id, err)
	}
	return &m, nil
}

// ListByAccount returns paginated transactions for a given account (debit or credit side).
func (p *TransactionProjection) ListByAccount(ctx context.Context, accountID uuid.UUID, limit, offset int) ([]*TransactionReadModel, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	countQ := `
		SELECT COUNT(*) FROM transactions.transactions
		WHERE debit_account_id = $1 OR credit_account_id = $1`
	var total int64
	if err := p.db.QueryRow(ctx, countQ, accountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("transaction projection: count for account: %w", err)
	}

	query := `
		SELECT id, idempotency_key, transaction_type, channel,
		       amount_kobo, amount_kobo::float / 100, currency,
		       debit_account_id, credit_account_id,
		       status, narration, COALESCE(reference, ''),
		       failure_reason, failure_code,
		       initiated_at, settled_at, failed_at, version
		FROM transactions.transactions
		WHERE debit_account_id = $1 OR credit_account_id = $1
		ORDER BY initiated_at DESC
		LIMIT $2 OFFSET $3`

	rows, err := p.db.Query(ctx, query, accountID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("transaction projection: list by account: %w", err)
	}
	defer rows.Close()

	var txns []*TransactionReadModel
	for rows.Next() {
		var m TransactionReadModel
		if err := rows.Scan(
			&m.ID, &m.IdempotencyKey, &m.Type, &m.Channel,
			&m.AmountKobo, &m.AmountNaira, &m.Currency,
			&m.DebitAccountID, &m.CreditAccountID,
			&m.Status, &m.Narration, &m.Reference,
			&m.FailureReason, &m.FailureCode,
			&m.InitiatedAt, &m.SettledAt, &m.FailedAt, &m.Version,
		); err != nil {
			return nil, 0, fmt.Errorf("transaction projection: scan: %w", err)
		}
		txns = append(txns, &m)
	}
	return txns, total, nil
}

// SumTodayDebits returns the total kobo debited from an account today (UTC).
// Used to enforce daily debit limits across all transaction types.
func (p *TransactionProjection) SumTodayDebits(ctx context.Context, accountID uuid.UUID) (int64, error) {
	query := `
		SELECT COALESCE(SUM(amount_kobo), 0)
		FROM transactions.transactions
		WHERE debit_account_id = $1
		  AND status = 'SETTLED'
		  AND initiated_at >= date_trunc('day', NOW() AT TIME ZONE 'UTC')`

	var total int64
	if err := p.db.QueryRow(ctx, query, accountID).Scan(&total); err != nil {
		return 0, fmt.Errorf("transaction projection: sum today debits: %w", err)
	}
	return total, nil
}

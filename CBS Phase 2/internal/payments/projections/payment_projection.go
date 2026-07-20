package projections

import (
	"context"
	"fmt"
	"time"

	"github.com/cbs/core/internal/payments/aggregate"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
)

// PaymentProjection writes and updates the payments.payments read model.
type PaymentProjection struct {
	db *postgres.Pool
}

func NewPaymentProjection(db *postgres.Pool) *PaymentProjection {
	return &PaymentProjection{db: db}
}

// OnPaymentInstructed inserts the initial payment record.
func (p *PaymentProjection) OnPaymentInstructed(ctx context.Context, paymentID uuid.UUID, e aggregate.PaymentInstructed) error {
	streamID := fmt.Sprintf("payment-%s", paymentID.String())
	query := `
		INSERT INTO payments.payments (
			id, payment_reference, direction, rail_type,
			amount_kobo, currency,
			customer_account_id, suspense_account_id,
			counterparty_account_number, counterparty_bank_code,
			counterparty_bank_name, counterparty_name,
			status, instructed_at,
			version, event_stream_id, last_event_id
		) VALUES (
			$1,$2,$3,$4, $5,$6, $7,$8, $9,$10,$11,$12, $13,$14, $15,$16,$17
		)
		ON CONFLICT (id) DO NOTHING`

	_, err := p.db.Exec(ctx, query,
		paymentID, e.PaymentReference, string(e.Direction), string(e.RailType),
		e.AmountKobo, string(e.Currency),
		e.CustomerAccountID, e.SuspenseAccountID,
		e.CounterpartyAccountNumber, e.CounterpartyBankCode,
		e.CounterpartyBankName, nullableStr(e.CounterpartyName),
		"INSTRUCTED", e.OccurredAt,
		1, streamID, uuid.New(),
	)
	if err != nil {
		return fmt.Errorf("payment projection: on instructed: %w", err)
	}
	return nil
}

// OnPaymentProcessing updates status to PROCESSING.
func (p *PaymentProjection) OnPaymentProcessing(ctx context.Context, paymentID uuid.UUID, occurredAt time.Time) error {
	_, err := p.db.Exec(ctx, `
		UPDATE payments.payments
		SET status='PROCESSING', processing_at=$1, version=version+1, last_event_id=$2
		WHERE id=$3`,
		occurredAt, uuid.New(), paymentID,
	)
	if err != nil {
		return fmt.Errorf("payment projection: on processing: %w", err)
	}
	return nil
}

// OnPaymentSettled updates status to SETTLED with the settlement reference.
func (p *PaymentProjection) OnPaymentSettled(ctx context.Context, paymentID uuid.UUID, settlementRef string, occurredAt time.Time) error {
	_, err := p.db.Exec(ctx, `
		UPDATE payments.payments
		SET status='SETTLED', settlement_reference=$1, settled_at=$2, version=version+1, last_event_id=$3
		WHERE id=$4`,
		settlementRef, occurredAt, uuid.New(), paymentID,
	)
	if err != nil {
		return fmt.Errorf("payment projection: on settled: %w", err)
	}
	return nil
}

// OnPaymentFailed updates status to FAILED.
func (p *PaymentProjection) OnPaymentFailed(ctx context.Context, paymentID uuid.UUID, reason, code string, occurredAt time.Time) error {
	_, err := p.db.Exec(ctx, `
		UPDATE payments.payments
		SET status='FAILED', failure_reason=$1, failure_code=$2, failed_at=$3, version=version+1, last_event_id=$4
		WHERE id=$5`,
		reason, code, occurredAt, uuid.New(), paymentID,
	)
	if err != nil {
		return fmt.Errorf("payment projection: on failed: %w", err)
	}
	return nil
}

// ── Read queries ──────────────────────────────────────────────────────────────

// PaymentReadModel is the PostgreSQL read model for a payment.
type PaymentReadModel struct {
	ID                        uuid.UUID  `json:"id"`
	PaymentReference          string     `json:"payment_reference"`
	SettlementReference       *string    `json:"settlement_reference,omitempty"`
	Direction                 string     `json:"direction"`
	RailType                  string     `json:"rail_type"`
	AmountKobo                int64      `json:"amount_kobo"`
	AmountNaira               float64    `json:"amount_naira"`
	Currency                  string     `json:"currency"`
	CustomerAccountID         uuid.UUID  `json:"customer_account_id"`
	SuspenseAccountID         uuid.UUID  `json:"suspense_account_id"`
	CounterpartyAccountNumber string     `json:"counterparty_account_number"`
	CounterpartyBankCode      string     `json:"counterparty_bank_code"`
	CounterpartyBankName      string     `json:"counterparty_bank_name"`
	CounterpartyName          *string    `json:"counterparty_name,omitempty"`
	Status                    string     `json:"status"`
	FailureReason             *string    `json:"failure_reason,omitempty"`
	InstructedAt              time.Time  `json:"instructed_at"`
	ProcessingAt              *time.Time `json:"processing_at,omitempty"`
	SettledAt                 *time.Time `json:"settled_at,omitempty"`
	FailedAt                  *time.Time `json:"failed_at,omitempty"`
	Version                   int64      `json:"version"`
}

// FindByID retrieves a payment read model from PostgreSQL.
func (p *PaymentProjection) FindByID(ctx context.Context, id uuid.UUID) (*PaymentReadModel, error) {
	query := `
		SELECT id, payment_reference, settlement_reference, direction, rail_type,
		       amount_kobo, amount_kobo::float / 100, currency,
		       customer_account_id, suspense_account_id,
		       counterparty_account_number, counterparty_bank_code,
		       counterparty_bank_name, counterparty_name,
		       status, failure_reason,
		       instructed_at, processing_at, settled_at, failed_at, version
		FROM payments.payments
		WHERE id = $1`

	row := p.db.QueryRow(ctx, query, id)
	var m PaymentReadModel
	err := row.Scan(
		&m.ID, &m.PaymentReference, &m.SettlementReference, &m.Direction, &m.RailType,
		&m.AmountKobo, &m.AmountNaira, &m.Currency,
		&m.CustomerAccountID, &m.SuspenseAccountID,
		&m.CounterpartyAccountNumber, &m.CounterpartyBankCode,
		&m.CounterpartyBankName, &m.CounterpartyName,
		&m.Status, &m.FailureReason,
		&m.InstructedAt, &m.ProcessingAt, &m.SettledAt, &m.FailedAt, &m.Version,
	)
	if err != nil {
		return nil, fmt.Errorf("payment projection: find by id %s: %w", id, err)
	}
	return &m, nil
}

// List returns paginated payments, optionally filtered by direction and status.
func (p *PaymentProjection) List(ctx context.Context, direction, status string, limit, offset int) ([]*PaymentReadModel, int64, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	countQuery := `SELECT COUNT(*) FROM payments.payments WHERE ($1 = '' OR direction = $1) AND ($2 = '' OR status = $2)`
	var total int64
	if err := p.db.QueryRow(ctx, countQuery, direction, status).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("payment projection: count: %w", err)
	}

	query := `
		SELECT id, payment_reference, settlement_reference, direction, rail_type,
		       amount_kobo, amount_kobo::float / 100, currency,
		       customer_account_id, suspense_account_id,
		       counterparty_account_number, counterparty_bank_code,
		       counterparty_bank_name, counterparty_name,
		       status, failure_reason,
		       instructed_at, processing_at, settled_at, failed_at, version
		FROM payments.payments
		WHERE ($1 = '' OR direction = $1) AND ($2 = '' OR status = $2)
		ORDER BY instructed_at DESC
		LIMIT $3 OFFSET $4`

	rows, err := p.db.Query(ctx, query, direction, status, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("payment projection: list: %w", err)
	}
	defer rows.Close()

	var payments []*PaymentReadModel
	for rows.Next() {
		var m PaymentReadModel
		if err := rows.Scan(
			&m.ID, &m.PaymentReference, &m.SettlementReference, &m.Direction, &m.RailType,
			&m.AmountKobo, &m.AmountNaira, &m.Currency,
			&m.CustomerAccountID, &m.SuspenseAccountID,
			&m.CounterpartyAccountNumber, &m.CounterpartyBankCode,
			&m.CounterpartyBankName, &m.CounterpartyName,
			&m.Status, &m.FailureReason,
			&m.InstructedAt, &m.ProcessingAt, &m.SettledAt, &m.FailedAt, &m.Version,
		); err != nil {
			return nil, 0, fmt.Errorf("payment projection: scan: %w", err)
		}
		payments = append(payments, &m)
	}
	return payments, total, nil
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

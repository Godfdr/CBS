// Package projections handles writing PostgreSQL read models from account domain events.
// Projections are rebuilt by replaying events — they are always reconstructable.
package projections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cbs/core/internal/accounts/aggregate"
	cbserrors "github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// AccountProjection writes and updates the accounts.accounts read model.
type AccountProjection struct {
	db *postgres.Pool
}

func NewAccountProjection(db *postgres.Pool) *AccountProjection {
	return &AccountProjection{db: db}
}

// OnAccountOpened handles AccountOpened — inserts a new row.
func (p *AccountProjection) OnAccountOpened(ctx context.Context, e aggregate.AccountOpened) error {
	streamID := fmt.Sprintf("account-%s", e.AggID.String())

	query := `
		INSERT INTO accounts.accounts (
			id, account_number, customer_id, product_id,
			account_type, currency, account_label, status,
			daily_debit_limit, single_txn_limit, balance_floor, balance_ceiling,
			version, event_stream_id,
			opened_at, opened_by, updated_at, last_event_id
		) VALUES (
			$1, $2, $3, $4,
			$5, $6, $7, $8,
			$9, $10, $11, $12,
			$13, $14,
			$15, $16, $17, $18
		)
		ON CONFLICT (id) DO NOTHING`

	_, err := p.db.Exec(ctx, query,
		e.AggID,
		e.AccountNumber,
		e.CustomerID,
		e.ProductID,
		string(e.AccountType),
		e.Currency,
		nullableStr(e.AccountLabel),
		"ACTIVE",
		e.DailyDebitLimit,
		e.SingleTxnLimit,
		e.BalanceFloor,
		e.BalanceCeiling,
		1,
		streamID,
		e.OccurredAt,
		e.OpenedBy,
		e.OccurredAt,
		uuid.New(),
	)
	if err != nil {
		return fmt.Errorf("account projection: on opened: %w", err)
	}
	return nil
}

// OnAccountFrozen handles AccountFrozen — updates status and freeze metadata.
func (p *AccountProjection) OnAccountFrozen(ctx context.Context, e aggregate.EvtAccountFrozen, accountID uuid.UUID) error {
	query := `
		UPDATE accounts.accounts
		SET status        = 'FROZEN',
		    frozen_reason = $1,
		    frozen_at     = $2,
		    updated_at    = $2,
		    version       = version + 1,
		    last_event_id = $3
		WHERE id = $4`

	_, err := p.db.Exec(ctx, query, nullableStr(e.Reason), e.OccurredAt, uuid.New(), accountID)
	if err != nil {
		return fmt.Errorf("account projection: on frozen: %w", err)
	}
	return nil
}

// OnAccountUnfrozen handles AccountUnfrozen — reinstates ACTIVE status.
func (p *AccountProjection) OnAccountUnfrozen(ctx context.Context, e aggregate.EvtAccountUnfrozen, accountID uuid.UUID) error {
	query := `
		UPDATE accounts.accounts
		SET status        = 'ACTIVE',
		    frozen_reason = NULL,
		    frozen_at     = NULL,
		    updated_at    = $1,
		    version       = version + 1,
		    last_event_id = $2
		WHERE id = $3`

	_, err := p.db.Exec(ctx, query, e.OccurredAt, uuid.New(), accountID)
	if err != nil {
		return fmt.Errorf("account projection: on unfrozen: %w", err)
	}
	return nil
}

// OnLimitsUpdated handles AccountLimitsUpdated — updates the account's limits.
func (p *AccountProjection) OnLimitsUpdated(ctx context.Context, e aggregate.AccountLimitsUpdated, accountID uuid.UUID) error {
	query := `
		UPDATE accounts.accounts
		SET daily_debit_limit = $1,
		    single_txn_limit  = $2,
		    updated_at        = $3,
		    version           = version + 1,
		    last_event_id     = $4
		WHERE id = $5`

	_, err := p.db.Exec(ctx, query, e.DailyDebitLimit, e.SingleTxnLimit, e.OccurredAt, uuid.New(), accountID)
	if err != nil {
		return fmt.Errorf("account projection: on limits updated: %w", err)
	}
	return nil
}

// ── Read queries (projection → HTTP response) ──────────────────────────────

// AccountReadModel is the PostgreSQL read model for an account.
type AccountReadModel struct {
	ID              uuid.UUID `json:"id"`
	AccountNumber   string    `json:"account_number"`
	CustomerID      uuid.UUID `json:"customer_id"`
	ProductID       uuid.UUID `json:"product_id"`
	AccountType     string    `json:"account_type"`
	Currency        string    `json:"currency"`
	AccountLabel    *string   `json:"account_label,omitempty"`
	Status          string    `json:"status"`
	DailyDebitLimit *int64    `json:"daily_debit_limit,omitempty"`
	SingleTxnLimit  *int64    `json:"single_txn_limit,omitempty"`
	BalanceFloor    int64     `json:"balance_floor"`
	BalanceCeiling  *int64    `json:"balance_ceiling,omitempty"`
	Version         int64     `json:"version"`
	OpenedAt        time.Time `json:"opened_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

const selectAccountColumns = `
	id, account_number, customer_id, product_id,
	account_type, currency, account_label, status,
	daily_debit_limit, single_txn_limit, balance_floor, balance_ceiling,
	version, opened_at, updated_at`

func scanAccount(row interface {
	Scan(dest ...any) error
}) (*AccountReadModel, error) {
	var m AccountReadModel
	err := row.Scan(
		&m.ID, &m.AccountNumber, &m.CustomerID, &m.ProductID,
		&m.AccountType, &m.Currency, &m.AccountLabel, &m.Status,
		&m.DailyDebitLimit, &m.SingleTxnLimit, &m.BalanceFloor, &m.BalanceCeiling,
		&m.Version, &m.OpenedAt, &m.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// FindByID retrieves an account read model from PostgreSQL.
func (p *AccountProjection) FindByID(ctx context.Context, id uuid.UUID) (*AccountReadModel, error) {
	query := `SELECT` + selectAccountColumns + ` FROM accounts.accounts WHERE id = $1`
	m, err := scanAccount(p.db.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, cbserrors.New(cbserrors.CodeNotFound, fmt.Sprintf("account %s not found", id))
		}
		return nil, fmt.Errorf("account projection: find by id: %w", err)
	}
	return m, nil
}

// ListParams holds pagination parameters for listing accounts.
type ListParams struct {
	Limit  int
	Offset int
}

// List retrieves a paginated list of accounts from PostgreSQL, most recently opened first.
func (p *AccountProjection) List(ctx context.Context, params ListParams) ([]*AccountReadModel, int64, error) {
	if params.Limit <= 0 || params.Limit > 100 {
		params.Limit = 20
	}

	var total int64
	if err := p.db.QueryRow(ctx, `SELECT COUNT(*) FROM accounts.accounts WHERE status != 'CLOSED'`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("account projection: count: %w", err)
	}

	query := `SELECT` + selectAccountColumns + `
		FROM accounts.accounts
		WHERE status != 'CLOSED'
		ORDER BY opened_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := p.db.Query(ctx, query, params.Limit, params.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("account projection: list: %w", err)
	}
	defer rows.Close()

	var accounts []*AccountReadModel
	for rows.Next() {
		m, err := scanAccount(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("account projection: scan: %w", err)
		}
		accounts = append(accounts, m)
	}
	return accounts, total, nil
}

// ListByCustomer retrieves all accounts belonging to a given customer.
func (p *AccountProjection) ListByCustomer(ctx context.Context, customerID uuid.UUID) ([]*AccountReadModel, error) {
	query := `SELECT` + selectAccountColumns + `
		FROM accounts.accounts
		WHERE customer_id = $1
		ORDER BY opened_at DESC`

	rows, err := p.db.Query(ctx, query, customerID)
	if err != nil {
		return nil, fmt.Errorf("account projection: list by customer: %w", err)
	}
	defer rows.Close()

	var accounts []*AccountReadModel
	for rows.Next() {
		m, err := scanAccount(rows)
		if err != nil {
			return nil, fmt.Errorf("account projection: scan: %w", err)
		}
		accounts = append(accounts, m)
	}
	return accounts, nil
}

// BalanceReadModel mirrors the ledger.account_balances view for a single account.
type BalanceReadModel struct {
	AccountID   uuid.UUID `json:"account_id"`
	AccountNo   string    `json:"account_number"`
	AccountType string    `json:"account_type"`
	Currency    string    `json:"currency"`
	EntryCount  int64     `json:"entry_count"`
	BalanceKobo int64     `json:"balance_kobo"`
	NaturalKobo int64     `json:"natural_balance_kobo"`
}

// GetBalance reads the computed balance for one account from the ledger's
// account_balances view (owned by the ledger bounded context — read-only here).
func (p *AccountProjection) GetBalance(ctx context.Context, accountID uuid.UUID) (*BalanceReadModel, error) {
	query := `
		SELECT account_id, account_number, account_type, currency,
		       entry_count, balance_kobo, natural_balance_kobo
		FROM ledger.account_balances
		WHERE account_id = $1`

	var b BalanceReadModel
	err := p.db.QueryRow(ctx, query, accountID).Scan(
		&b.AccountID, &b.AccountNo, &b.AccountType, &b.Currency,
		&b.EntryCount, &b.BalanceKobo, &b.NaturalKobo,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, cbserrors.New(cbserrors.CodeNotFound, fmt.Sprintf("account %s not found", accountID))
		}
		return nil, fmt.Errorf("account projection: get balance: %w", err)
	}
	return &b, nil
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

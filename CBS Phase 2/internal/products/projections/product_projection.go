// Package projections handles writing PostgreSQL read models from product domain events.
package projections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cbs/core/internal/products/aggregate"
	cbserrors "github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ProductProjection writes and updates the products.products read model.
type ProductProjection struct {
	db *postgres.Pool
}

func NewProductProjection(db *postgres.Pool) *ProductProjection {
	return &ProductProjection{db: db}
}

// OnProductCreated handles ProductCreated — inserts a new row.
// Unlike account/customer opening, product_code is client-supplied and
// enforced UNIQUE at the DB level, so a failure here is propagated as a
// real error rather than swallowed — the caller must know the create failed.
func (p *ProductProjection) OnProductCreated(ctx context.Context, e aggregate.ProductCreated) error {
	streamID := fmt.Sprintf("product-%s", e.AggID.String())

	query := `
		INSERT INTO products.products (
			id, product_code, product_name, product_type, currency, description,
			min_kyc_tier, eligible_customer_types,
			min_opening_balance, min_operating_balance, max_balance,
			daily_debit_limit, single_txn_limit, monthly_debit_limit,
			status, version, event_stream_id,
			created_at, updated_at, last_event_id
		) VALUES (
			$1, $2, $3, $4, $5, $6,
			$7, $8,
			$9, $10, $11,
			$12, $13, $14,
			$15, $16, $17,
			$18, $19, $20
		)`

	_, err := p.db.Exec(ctx, query,
		e.AggID, e.ProductCode, e.ProductName, string(e.ProductType), e.Currency, nullableStr(e.Description),
		e.MinKYCTier, e.EligibleCustomerTypes,
		e.MinOpeningBalance, e.MinOperatingBalance, e.MaxBalance,
		e.DailyDebitLimit, e.SingleTxnLimit, e.MonthlyDebitLimit,
		"ACTIVE", 1, streamID,
		e.OccurredAt, e.OccurredAt, uuid.New(),
	)
	if err != nil {
		return fmt.Errorf("product projection: on created: %w", err)
	}
	return nil
}

// OnProductActivated handles ProductActivated.
func (p *ProductProjection) OnProductActivated(ctx context.Context, e aggregate.ProductActivated, productID uuid.UUID) error {
	return p.updateStatus(ctx, productID, "ACTIVE", e.OccurredAt)
}

// OnProductDeactivated handles ProductDeactivated.
func (p *ProductProjection) OnProductDeactivated(ctx context.Context, e aggregate.ProductDeactivated, productID uuid.UUID) error {
	return p.updateStatus(ctx, productID, "INACTIVE", e.OccurredAt)
}

// OnProductDiscontinued handles ProductDiscontinued.
func (p *ProductProjection) OnProductDiscontinued(ctx context.Context, e aggregate.EvtProductDiscontinued, productID uuid.UUID) error {
	return p.updateStatus(ctx, productID, "DISCONTINUED", e.OccurredAt)
}

func (p *ProductProjection) updateStatus(ctx context.Context, productID uuid.UUID, status string, occurredAt time.Time) error {
	query := `
		UPDATE products.products
		SET status        = $1,
		    updated_at    = $2,
		    version       = version + 1,
		    last_event_id = $3
		WHERE id = $4`

	_, err := p.db.Exec(ctx, query, status, occurredAt, uuid.New(), productID)
	if err != nil {
		return fmt.Errorf("product projection: update status: %w", err)
	}
	return nil
}

// ── Read queries (projection → HTTP response) ──────────────────────────────

// ProductReadModel is the PostgreSQL read model for a product.
type ProductReadModel struct {
	ID                    uuid.UUID `json:"id"`
	ProductCode           string    `json:"product_code"`
	ProductName           string    `json:"product_name"`
	ProductType           string    `json:"product_type"`
	Currency              string    `json:"currency"`
	Description           *string   `json:"description,omitempty"`
	MinKYCTier            int8      `json:"min_kyc_tier"`
	EligibleCustomerTypes []string  `json:"eligible_customer_types"`
	MinOpeningBalance     int64     `json:"min_opening_balance"`
	MinOperatingBalance   int64     `json:"min_operating_balance"`
	MaxBalance            *int64    `json:"max_balance,omitempty"`
	DailyDebitLimit       *int64    `json:"daily_debit_limit,omitempty"`
	SingleTxnLimit        *int64    `json:"single_txn_limit,omitempty"`
	MonthlyDebitLimit     *int64    `json:"monthly_debit_limit,omitempty"`
	Status                string    `json:"status"`
	Version               int64     `json:"version"`
	CreatedAt             time.Time `json:"created_at"`
	UpdatedAt             time.Time `json:"updated_at"`
}

const selectProductColumns = `
	id, product_code, product_name, product_type, currency, description,
	min_kyc_tier, eligible_customer_types,
	min_opening_balance, min_operating_balance, max_balance,
	daily_debit_limit, single_txn_limit, monthly_debit_limit,
	status, version, created_at, updated_at`

func scanProduct(row interface {
	Scan(dest ...any) error
}) (*ProductReadModel, error) {
	var m ProductReadModel
	err := row.Scan(
		&m.ID, &m.ProductCode, &m.ProductName, &m.ProductType, &m.Currency, &m.Description,
		&m.MinKYCTier, &m.EligibleCustomerTypes,
		&m.MinOpeningBalance, &m.MinOperatingBalance, &m.MaxBalance,
		&m.DailyDebitLimit, &m.SingleTxnLimit, &m.MonthlyDebitLimit,
		&m.Status, &m.Version, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// FindByID retrieves a product read model from PostgreSQL.
func (p *ProductProjection) FindByID(ctx context.Context, id uuid.UUID) (*ProductReadModel, error) {
	query := `SELECT` + selectProductColumns + ` FROM products.products WHERE id = $1`
	m, err := scanProduct(p.db.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, cbserrors.New(cbserrors.CodeNotFound, fmt.Sprintf("product %s not found", id))
		}
		return nil, fmt.Errorf("product projection: find by id: %w", err)
	}
	return m, nil
}

// ExistsByCode reports whether a product with the given product_code already exists.
func (p *ProductProjection) ExistsByCode(ctx context.Context, code string) (bool, error) {
	var exists bool
	err := p.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products.products WHERE product_code = $1)`, code).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("product projection: exists by code: %w", err)
	}
	return exists, nil
}

// ListParams holds pagination parameters for listing products.
type ListParams struct {
	Limit  int
	Offset int
}

// List retrieves a paginated list of products from PostgreSQL, newest first.
func (p *ProductProjection) List(ctx context.Context, params ListParams) ([]*ProductReadModel, int64, error) {
	if params.Limit <= 0 || params.Limit > 100 {
		params.Limit = 20
	}

	var total int64
	if err := p.db.QueryRow(ctx, `SELECT COUNT(*) FROM products.products`).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("product projection: count: %w", err)
	}

	query := `SELECT` + selectProductColumns + `
		FROM products.products
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := p.db.Query(ctx, query, params.Limit, params.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("product projection: list: %w", err)
	}
	defer rows.Close()

	var products []*ProductReadModel
	for rows.Next() {
		m, err := scanProduct(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("product projection: scan: %w", err)
		}
		products = append(products, m)
	}
	return products, total, nil
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

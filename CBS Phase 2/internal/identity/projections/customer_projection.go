// Package projections handles writing PostgreSQL read models from domain events.
// Projections are rebuilt by replaying events — they are always reconstructable.
package projections

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cbs/core/internal/identity/aggregate"
	cbserrors "github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CustomerProjection writes and updates the identity.customers read model.
type CustomerProjection struct {
	db *postgres.Pool
}

func NewCustomerProjection(db *postgres.Pool) *CustomerProjection {
	return &CustomerProjection{db: db}
}

// OnCustomerCreated handles the CustomerCreated event — inserts a new row.
func (p *CustomerProjection) OnCustomerCreated(ctx context.Context, e aggregate.CustomerCreated) error {
	query := `
		INSERT INTO identity.customers (
			id, cif_number, customer_type,
			first_name, last_name, middle_name, date_of_birth, nationality,
			company_name, registration_number, tax_id,
			kyc_status, kyc_tier, status, risk_rating,
			version, event_stream_id, created_at, updated_at, last_event_id
		) VALUES (
			$1, $2, $3,
			$4, $5, $6, $7, $8,
			$9, $10, $11,
			$12, $13, $14, $15,
			$16, $17, $18, $19, $20
		)
		ON CONFLICT (id) DO NOTHING`

	streamID := fmt.Sprintf("customer-%s", e.AggID.String())

	_, err := p.db.Exec(ctx, query,
		e.AggID,
		e.CIFNumber,
		string(e.Type),
		nullableStr(e.FirstName),
		nullableStr(e.LastName),
		nullableStr(e.MiddleName),
		e.DateOfBirth,
		nullableStr(e.Nationality),
		nullableStr(e.CompanyName),
		nullableStr(e.RegistrationNumber),
		nullableStr(e.TaxID),
		"PENDING",   // KYC status starts at PENDING
		1,           // KYC tier starts at 1
		"ACTIVE",    // status starts ACTIVE
		"LOW",       // risk rating starts LOW
		1,           // version
		streamID,
		e.OccurredAt,
		e.OccurredAt,
		uuid.New(), // last_event_id
	)
	if err != nil {
		return fmt.Errorf("customer projection: on created: %w", err)
	}
	return nil
}

// OnKYCStatusUpdated handles KYCStatusUpdated — updates KYC fields.
func (p *CustomerProjection) OnKYCStatusUpdated(ctx context.Context, e aggregate.KYCStatusUpdated, customerID uuid.UUID) error {
	// $6 duplicates $1's value under its own placeholder — reusing $1 inside
	// the CASE condition made Postgres's extended-protocol type inference
	// fail with "inconsistent types deduced for parameter $1" (SQLSTATE 42P08),
	// silently discarded by the caller's non-fatal projection error handling.
	query := `
		UPDATE identity.customers
		SET kyc_status    = $1,
		    kyc_tier      = $2,
		    kyc_verified_at = CASE WHEN $6 = 'VERIFIED' THEN $3 ELSE kyc_verified_at END,
		    updated_at    = $3,
		    version       = version + 1,
		    last_event_id = $4
		WHERE id = $5`

	_, err := p.db.Exec(ctx, query,
		string(e.KYCStatus),
		e.KYCTier,
		e.OccurredAt,
		uuid.New(),
		customerID,
		string(e.KYCStatus),
	)
	if err != nil {
		return fmt.Errorf("customer projection: on kyc updated: %w", err)
	}
	return nil
}

// OnCustomerFrozen handles CustomerFrozen — updates status and freeze metadata.
func (p *CustomerProjection) OnCustomerFrozen(ctx context.Context, e aggregate.EvtCustomerFrozen, customerID uuid.UUID) error {
	query := `
		UPDATE identity.customers
		SET status       = 'FROZEN',
		    frozen_at    = $1,
		    updated_at   = $1,
		    version      = version + 1,
		    last_event_id = $2
		WHERE id = $3`

	_, err := p.db.Exec(ctx, query, e.OccurredAt, uuid.New(), customerID)
	if err != nil {
		return fmt.Errorf("customer projection: on frozen: %w", err)
	}
	return nil
}

// OnCustomerUnfrozen handles CustomerUnfrozen — reinstates ACTIVE status.
func (p *CustomerProjection) OnCustomerUnfrozen(ctx context.Context, e aggregate.EvtCustomerUnfrozen, customerID uuid.UUID) error {
	query := `
		UPDATE identity.customers
		SET status       = 'ACTIVE',
		    frozen_at    = NULL,
		    updated_at   = $1,
		    version      = version + 1,
		    last_event_id = $2
		WHERE id = $3`

	_, err := p.db.Exec(ctx, query, e.OccurredAt, uuid.New(), customerID)
	if err != nil {
		return fmt.Errorf("customer projection: on unfrozen: %w", err)
	}
	return nil
}

// ── Read queries (projection → HTTP response) ─────────────────────────────

// CustomerReadModel is the PostgreSQL read model for a customer.
type CustomerReadModel struct {
	ID                 uuid.UUID  `json:"id"`
	CIFNumber          string     `json:"cif_number"`
	CustomerType       string     `json:"customer_type"`
	FirstName          *string    `json:"first_name,omitempty"`
	LastName           *string    `json:"last_name,omitempty"`
	MiddleName         *string    `json:"middle_name,omitempty"`
	DateOfBirth        *time.Time `json:"date_of_birth,omitempty"`
	Nationality        *string    `json:"nationality,omitempty"`
	CompanyName        *string    `json:"company_name,omitempty"`
	RegistrationNumber *string    `json:"registration_number,omitempty"`
	TaxID              *string    `json:"tax_id,omitempty"`
	KYCStatus          string     `json:"kyc_status"`
	KYCTier            int8       `json:"kyc_tier"`
	Status             string     `json:"status"`
	RiskRating         string     `json:"risk_rating"`
	Version            int64      `json:"version"`
	CreatedAt          time.Time  `json:"created_at"`
	UpdatedAt          time.Time  `json:"updated_at"`
}

// FindByID retrieves a customer read model from PostgreSQL.
func (p *CustomerProjection) FindByID(ctx context.Context, id uuid.UUID) (*CustomerReadModel, error) {
	query := `
		SELECT id, cif_number, customer_type,
		       first_name, last_name, middle_name, date_of_birth, nationality,
		       company_name, registration_number, tax_id,
		       kyc_status, kyc_tier, status, risk_rating,
		       version, created_at, updated_at
		FROM identity.customers
		WHERE id = $1`

	row := p.db.QueryRow(ctx, query, id)
	var m CustomerReadModel
	err := row.Scan(
		&m.ID, &m.CIFNumber, &m.CustomerType,
		&m.FirstName, &m.LastName, &m.MiddleName, &m.DateOfBirth, &m.Nationality,
		&m.CompanyName, &m.RegistrationNumber, &m.TaxID,
		&m.KYCStatus, &m.KYCTier, &m.Status, &m.RiskRating,
		&m.Version, &m.CreatedAt, &m.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, cbserrors.New(cbserrors.CodeNotFound, fmt.Sprintf("customer %s not found", id))
		}
		return nil, fmt.Errorf("customer projection: find by id: %w", err)
	}
	return &m, nil
}

// ListParams holds pagination parameters for listing customers.
type ListParams struct {
	Limit  int
	Offset int
	Search string // optional name/CIF search
}

// List retrieves a paginated list of customers from PostgreSQL.
func (p *CustomerProjection) List(ctx context.Context, params ListParams) ([]*CustomerReadModel, int64, error) {
	if params.Limit <= 0 || params.Limit > 100 {
		params.Limit = 20
	}

	countQuery := `SELECT COUNT(*) FROM identity.customers WHERE status != 'CLOSED'`
	var total int64
	if err := p.db.QueryRow(ctx, countQuery).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("customer projection: count: %w", err)
	}

	query := `
		SELECT id, cif_number, customer_type,
		       first_name, last_name, middle_name, date_of_birth, nationality,
		       company_name, registration_number, tax_id,
		       kyc_status, kyc_tier, status, risk_rating,
		       version, created_at, updated_at
		FROM identity.customers
		WHERE status != 'CLOSED'
		ORDER BY created_at DESC
		LIMIT $1 OFFSET $2`

	rows, err := p.db.Query(ctx, query, params.Limit, params.Offset)
	if err != nil {
		return nil, 0, fmt.Errorf("customer projection: list: %w", err)
	}
	defer rows.Close()

	var customers []*CustomerReadModel
	for rows.Next() {
		var m CustomerReadModel
		if err := rows.Scan(
			&m.ID, &m.CIFNumber, &m.CustomerType,
			&m.FirstName, &m.LastName, &m.MiddleName, &m.DateOfBirth, &m.Nationality,
			&m.CompanyName, &m.RegistrationNumber, &m.TaxID,
			&m.KYCStatus, &m.KYCTier, &m.Status, &m.RiskRating,
			&m.Version, &m.CreatedAt, &m.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("customer projection: scan: %w", err)
		}
		customers = append(customers, &m)
	}

	return customers, total, nil
}

func nullableStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

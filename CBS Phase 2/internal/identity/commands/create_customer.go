// Package commands contains all write-side command handlers for the identity context.
package commands

import (
	"context"
	"fmt"
	"time"

	"github.com/cbs/core/internal/identity/aggregate"
	"github.com/cbs/core/internal/identity/projections"
	"github.com/cbs/core/internal/identity/repository"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/redis"
	"github.com/google/uuid"
)

// CreateCustomerCommand holds the input for creating a new customer.
type CreateCustomerCommand struct {
	// Individual fields
	FirstName   string     `json:"first_name"`
	LastName    string     `json:"last_name"`
	MiddleName  string     `json:"middle_name"`
	DateOfBirth *time.Time `json:"date_of_birth"`
	Nationality string     `json:"nationality"`

	// Corporate fields
	CompanyName        string `json:"company_name"`
	RegistrationNumber string `json:"registration_number"`
	TaxID              string `json:"tax_id"`

	// Shared
	CustomerType string `json:"customer_type"` // INDIVIDUAL | CORPORATE

	// Idempotency — client must provide this to prevent duplicates
	IdempotencyKey string `json:"-"` // from X-Idempotency-Key header
}

// CreateCustomerResult is returned on successful customer creation.
type CreateCustomerResult struct {
	CustomerID uuid.UUID `json:"id"`
	CIFNumber  string    `json:"cif_number"`
}

// CreateCustomerHandler orchestrates the CreateCustomer command.
type CreateCustomerHandler struct {
	repo       *repository.CustomerRepository
	projection *projections.CustomerProjection
	cifGen     *repository.CIFGenerator
	redis      *redis.Client
}

func NewCreateCustomerHandler(
	repo *repository.CustomerRepository,
	projection *projections.CustomerProjection,
	cifGen *repository.CIFGenerator,
	rdb *redis.Client,
) *CreateCustomerHandler {
	return &CreateCustomerHandler{
		repo:       repo,
		projection: projection,
		cifGen:     cifGen,
		redis:      rdb,
	}
}

// Handle executes the CreateCustomer command.
// Flow: idempotency check → CIF generation → aggregate creation → persist → project
func (h *CreateCustomerHandler) Handle(ctx context.Context, cmd CreateCustomerCommand) (*CreateCustomerResult, error) {
	// ── Layer 1: Idempotency check (Redis) ────────────────────────────────
	if cmd.IdempotencyKey != "" {
		existing, err := h.redis.GetIdempotencyValue(ctx, "create-customer:"+cmd.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("create customer: idempotency check: %w", err)
		}
		if existing != "" {
			// Already processed — parse and return cached result
			id, err := uuid.Parse(existing)
			if err != nil {
				return nil, fmt.Errorf("create customer: parse cached id: %w", err)
			}
			customer, err := h.projection.FindByID(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("create customer: find cached customer: %w", err)
			}
			return &CreateCustomerResult{
				CustomerID: customer.ID,
				CIFNumber:  customer.CIFNumber,
			}, nil
		}
	}

	// ── Generate CIF number ───────────────────────────────────────────────
	cifNumber, err := h.cifGen.Next(ctx)
	if err != nil {
		return nil, fmt.Errorf("create customer: generate CIF: %w", err)
	}

	// ── Build aggregate params ────────────────────────────────────────────
	customerID := uuid.New()
	params := aggregate.CreateCustomerParams{
		ID:                 customerID,
		CIFNumber:          cifNumber,
		Type:               aggregate.CustomerType(cmd.CustomerType),
		FirstName:          cmd.FirstName,
		LastName:           cmd.LastName,
		MiddleName:         cmd.MiddleName,
		DateOfBirth:        cmd.DateOfBirth,
		Nationality:        cmd.Nationality,
		CompanyName:        cmd.CompanyName,
		RegistrationNumber: cmd.RegistrationNumber,
		TaxID:              cmd.TaxID,
	}

	// ── Create aggregate (raises CustomerCreated event) ───────────────────
	customer, err := aggregate.Create(params)
	if err != nil {
		return nil, err // domain validation errors propagate as-is
	}

	// ── Persist to EventStoreDB (source of truth) ─────────────────────────
	if err := h.repo.Save(ctx, customer); err != nil {
		return nil, fmt.Errorf("create customer: save to event store: %w", err)
	}

	// ── Project to PostgreSQL (read model) ────────────────────────────────
	// Extract the CustomerCreated event from pending (now cleared after Save)
	// We re-derive it from the aggregate state for projection
	created := aggregate.CustomerCreated{
		CIFNumber:          cifNumber,
		Type:               aggregate.CustomerType(cmd.CustomerType),
		FirstName:          cmd.FirstName,
		LastName:           cmd.LastName,
		MiddleName:         cmd.MiddleName,
		DateOfBirth:        cmd.DateOfBirth,
		Nationality:        cmd.Nationality,
		CompanyName:        cmd.CompanyName,
		RegistrationNumber: cmd.RegistrationNumber,
		TaxID:              cmd.TaxID,
		OccurredAt:         customer.CreatedAt,
	}
	created.AggID = customerID

	if err := h.projection.OnCustomerCreated(ctx, created); err != nil {
		// Projection failure is non-fatal — EventStoreDB is the source of truth.
		// Log and continue; the projection can be rebuilt from events later.
		// In production, this would emit a metric/alert.
		_ = err // TODO: log projection failure
	}

	// ── Store idempotency key ─────────────────────────────────────────────
	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "create-customer:"+cmd.IdempotencyKey, customerID.String())
	}

	return &CreateCustomerResult{
		CustomerID: customerID,
		CIFNumber:  cifNumber,
	}, nil
}

// UpdateKYCCommand holds the input for updating a customer's KYC status.
type UpdateKYCCommand struct {
	CustomerID uuid.UUID `json:"-"` // from URL param
	KYCStatus  string    `json:"kyc_status"`
	KYCTier    int8      `json:"kyc_tier"`
}

// UpdateKYCHandler orchestrates the UpdateKYC command.
type UpdateKYCHandler struct {
	repo       *repository.CustomerRepository
	projection *projections.CustomerProjection
}

func NewUpdateKYCHandler(repo *repository.CustomerRepository, proj *projections.CustomerProjection) *UpdateKYCHandler {
	return &UpdateKYCHandler{repo: repo, projection: proj}
}

// Handle executes the UpdateKYC command.
func (h *UpdateKYCHandler) Handle(ctx context.Context, cmd UpdateKYCCommand) error {
	// Load aggregate from EventStoreDB (replay events)
	customer, err := h.repo.GetByID(ctx, cmd.CustomerID)
	if err != nil {
		return err
	}

	// Apply domain logic
	if err := customer.UpdateKYCStatus(
		aggregate.KYCStatus(cmd.KYCStatus),
		cmd.KYCTier,
	); err != nil {
		return err
	}

	// Persist new event
	if err := h.repo.Save(ctx, customer); err != nil {
		return fmt.Errorf("update kyc: save: %w", err)
	}

	// Update projection
	evt := aggregate.KYCStatusUpdated{
		KYCStatus:  aggregate.KYCStatus(cmd.KYCStatus),
		KYCTier:    cmd.KYCTier,
		OccurredAt: customer.UpdatedAt,
	}
	_ = h.projection.OnKYCStatusUpdated(ctx, evt, cmd.CustomerID)

	return nil
}

// FreezeCustomerCommand holds the input for freezing a customer.
type FreezeCustomerCommand struct {
	CustomerID uuid.UUID `json:"-"`
	Reason     string    `json:"reason"`
}

// FreezeCustomerHandler orchestrates the FreezeCustomer command.
type FreezeCustomerHandler struct {
	repo       *repository.CustomerRepository
	projection *projections.CustomerProjection
}

func NewFreezeCustomerHandler(repo *repository.CustomerRepository, proj *projections.CustomerProjection) *FreezeCustomerHandler {
	return &FreezeCustomerHandler{repo: repo, projection: proj}
}

func (h *FreezeCustomerHandler) Handle(ctx context.Context, cmd FreezeCustomerCommand) error {
	customer, err := h.repo.GetByID(ctx, cmd.CustomerID)
	if err != nil {
		return err
	}
	if err := customer.Freeze(cmd.Reason); err != nil {
		return err
	}
	if err := h.repo.Save(ctx, customer); err != nil {
		return fmt.Errorf("freeze customer: save: %w", err)
	}
	evt := aggregate.EvtCustomerFrozen{Reason: cmd.Reason, OccurredAt: customer.UpdatedAt}
	_ = h.projection.OnCustomerFrozen(ctx, evt, cmd.CustomerID)
	return nil
}

// validateKYCStatus ensures the provided string is a valid KYC status.
func validateKYCStatus(s string) error {
	valid := map[string]bool{
		"PENDING": true, "VERIFIED": true,
		"REJECTED": true, "EXPIRED": true, "UNDER_REVIEW": true,
	}
	if !valid[s] {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("invalid kyc_status: %s", s))
	}
	return nil
}

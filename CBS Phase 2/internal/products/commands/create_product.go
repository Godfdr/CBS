// Package commands contains all write-side command handlers for the products context.
package commands

import (
	"context"
	"fmt"

	"github.com/cbs/core/internal/products/aggregate"
	"github.com/cbs/core/internal/products/projections"
	"github.com/cbs/core/internal/products/repository"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/redis"
	"github.com/google/uuid"
)

// CreateProductCommand holds the input for adding a new product to the catalogue.
type CreateProductCommand struct {
	ProductCode           string   `json:"product_code"`
	ProductName           string   `json:"product_name"`
	ProductType           string   `json:"product_type"`
	Currency              string   `json:"currency"`
	Description           string   `json:"description"`
	MinKYCTier            int8     `json:"min_kyc_tier"`
	EligibleCustomerTypes []string `json:"eligible_customer_types"`
	MinOpeningBalance     int64    `json:"min_opening_balance"`
	MinOperatingBalance   int64    `json:"min_operating_balance"`
	MaxBalance            *int64   `json:"max_balance"`
	DailyDebitLimit       *int64   `json:"daily_debit_limit"`
	SingleTxnLimit        *int64   `json:"single_txn_limit"`
	MonthlyDebitLimit     *int64   `json:"monthly_debit_limit"`

	IdempotencyKey string `json:"-"` // from X-Idempotency-Key header
}

// CreateProductResult is returned on successful product creation.
type CreateProductResult struct {
	ProductID   uuid.UUID `json:"id"`
	ProductCode string    `json:"product_code"`
}

// CreateProductHandler orchestrates the CreateProduct command.
type CreateProductHandler struct {
	repo       *repository.ProductRepository
	projection *projections.ProductProjection
	redis      *redis.Client
}

func NewCreateProductHandler(repo *repository.ProductRepository, proj *projections.ProductProjection, rdb *redis.Client) *CreateProductHandler {
	return &CreateProductHandler{repo: repo, projection: proj, redis: rdb}
}

// Handle executes the CreateProduct command.
// Flow: idempotency check → product code uniqueness check → aggregate → persist → project
func (h *CreateProductHandler) Handle(ctx context.Context, cmd CreateProductCommand) (*CreateProductResult, error) {
	if cmd.IdempotencyKey != "" {
		existing, err := h.redis.GetIdempotencyValue(ctx, "create-product:"+cmd.IdempotencyKey)
		if err != nil {
			return nil, fmt.Errorf("create product: idempotency check: %w", err)
		}
		if existing != "" {
			id, err := uuid.Parse(existing)
			if err != nil {
				return nil, fmt.Errorf("create product: parse cached id: %w", err)
			}
			product, err := h.projection.FindByID(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("create product: find cached product: %w", err)
			}
			return &CreateProductResult{ProductID: product.ID, ProductCode: product.ProductCode}, nil
		}
	}

	// Product code is client-supplied and must be unique — checked up front
	// so we don't write an EventStoreDB stream for a doomed request.
	exists, err := h.projection.ExistsByCode(ctx, cmd.ProductCode)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New(errors.CodeAlreadyExists, fmt.Sprintf("product code %s already exists", cmd.ProductCode))
	}

	productID := uuid.New()
	product, err := aggregate.Create(aggregate.CreateProductParams{
		ID:                    productID,
		ProductCode:           cmd.ProductCode,
		ProductName:           cmd.ProductName,
		ProductType:           aggregate.ProductType(cmd.ProductType),
		Currency:              cmd.Currency,
		Description:           cmd.Description,
		MinKYCTier:            cmd.MinKYCTier,
		EligibleCustomerTypes: cmd.EligibleCustomerTypes,
		MinOpeningBalance:     cmd.MinOpeningBalance,
		MinOperatingBalance:   cmd.MinOperatingBalance,
		MaxBalance:            cmd.MaxBalance,
		DailyDebitLimit:       cmd.DailyDebitLimit,
		SingleTxnLimit:        cmd.SingleTxnLimit,
		MonthlyDebitLimit:     cmd.MonthlyDebitLimit,
	})
	if err != nil {
		return nil, err
	}

	if err := h.repo.Save(ctx, product); err != nil {
		return nil, fmt.Errorf("create product: save to event store: %w", err)
	}

	created := aggregate.ProductCreated{
		ProductCode:           cmd.ProductCode,
		ProductName:           cmd.ProductName,
		ProductType:           aggregate.ProductType(cmd.ProductType),
		Currency:              cmd.Currency,
		Description:           cmd.Description,
		MinKYCTier:            cmd.MinKYCTier,
		EligibleCustomerTypes: cmd.EligibleCustomerTypes,
		MinOpeningBalance:     cmd.MinOpeningBalance,
		MinOperatingBalance:   cmd.MinOperatingBalance,
		MaxBalance:            cmd.MaxBalance,
		DailyDebitLimit:       cmd.DailyDebitLimit,
		SingleTxnLimit:        cmd.SingleTxnLimit,
		MonthlyDebitLimit:     cmd.MonthlyDebitLimit,
		OccurredAt:            product.CreatedAt,
	}
	created.AggID = productID

	// Unlike account/customer opening, a projection failure here is fatal:
	// the up-front uniqueness check narrows the race but doesn't eliminate
	// it, and silently returning success on a failed insert would leave the
	// catalogue permanently missing this product from the read side.
	if err := h.projection.OnProductCreated(ctx, created); err != nil {
		return nil, fmt.Errorf("create product: project: %w", err)
	}

	if cmd.IdempotencyKey != "" {
		_, _ = h.redis.SetIdempotencyKey(ctx, "create-product:"+cmd.IdempotencyKey, productID.String())
	}

	return &CreateProductResult{ProductID: productID, ProductCode: cmd.ProductCode}, nil
}

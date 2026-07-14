package repository

import (
	"context"
	"fmt"

	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
)

// EligibilityChecker performs read-only lookups against the identity and
// products read models to validate an account can be opened. It does not
// own either bounded context — it only reads their projections.
type EligibilityChecker struct {
	db *postgres.Pool
}

func NewEligibilityChecker(db *postgres.Pool) *EligibilityChecker {
	return &EligibilityChecker{db: db}
}

// CustomerInfo is the subset of a customer read model needed to open an account.
type CustomerInfo struct {
	Status  string
	KYCTier int8
}

// GetCustomer looks up a customer's status and KYC tier.
func (c *EligibilityChecker) GetCustomer(ctx context.Context, customerID uuid.UUID) (*CustomerInfo, error) {
	var info CustomerInfo
	err := c.db.QueryRow(ctx,
		`SELECT status, kyc_tier FROM identity.customers WHERE id = $1`, customerID,
	).Scan(&info.Status, &info.KYCTier)
	if err != nil {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("customer %s not found", customerID))
	}
	return &info, nil
}

// ProductInfo is the subset of a product read model needed to open an account.
type ProductInfo struct {
	Status     string
	Currency   string
	MinKYCTier int8
}

// GetProduct looks up a product's status, currency, and minimum eligible KYC tier.
func (c *EligibilityChecker) GetProduct(ctx context.Context, productID uuid.UUID) (*ProductInfo, error) {
	var info ProductInfo
	err := c.db.QueryRow(ctx,
		`SELECT status, currency, min_kyc_tier FROM products.products WHERE id = $1`, productID,
	).Scan(&info.Status, &info.Currency, &info.MinKYCTier)
	if err != nil {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("product %s not found", productID))
	}
	return &info, nil
}

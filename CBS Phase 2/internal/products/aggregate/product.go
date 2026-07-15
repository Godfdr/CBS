// Package aggregate contains the Product aggregate.
package aggregate

import (
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/google/uuid"
)

// ProductType classifies the kind of financial product.
type ProductType string

const (
	Savings      ProductType = "SAVINGS"
	Current      ProductType = "CURRENT"
	FixedDeposit ProductType = "FIXED_DEPOSIT"
	Loan         ProductType = "LOAN"
	Overdraft    ProductType = "OVERDRAFT"
)

func (t ProductType) Valid() bool {
	switch t {
	case Savings, Current, FixedDeposit, Loan, Overdraft:
		return true
	default:
		return false
	}
}

// ProductStatus represents the lifecycle state of a product.
type ProductStatus string

const (
	ProductActive       ProductStatus = "ACTIVE"
	ProductInactive     ProductStatus = "INACTIVE"
	ProductDiscontinued ProductStatus = "DISCONTINUED"
)

// CustomerType mirrors identity.customers.customer_type — used to validate
// a product's eligible_customer_types list.
type CustomerType string

const (
	Individual CustomerType = "INDIVIDUAL"
	Corporate  CustomerType = "CORPORATE"
)

func (t CustomerType) Valid() bool {
	switch t {
	case Individual, Corporate:
		return true
	default:
		return false
	}
}

// Product is the aggregate governing a product's catalogue definition and lifecycle.
type Product struct {
	domain.AggregateRoot

	ProductCode           string
	ProductName           string
	ProductType           ProductType
	Currency              string
	Description           string
	MinKYCTier            int8
	EligibleCustomerTypes []string

	MinOpeningBalance   int64
	MinOperatingBalance int64
	MaxBalance          *int64

	DailyDebitLimit   *int64
	SingleTxnLimit    *int64
	MonthlyDebitLimit *int64

	Status ProductStatus

	CreatedAt time.Time
	UpdatedAt time.Time
}

// CreateProductParams holds the data required to create a new product.
type CreateProductParams struct {
	ID                    uuid.UUID
	ProductCode           string
	ProductName           string
	ProductType           ProductType
	Currency              string
	Description           string
	MinKYCTier            int8
	EligibleCustomerTypes []string
	MinOpeningBalance     int64
	MinOperatingBalance   int64
	MaxBalance            *int64
	DailyDebitLimit       *int64
	SingleTxnLimit        *int64
	MonthlyDebitLimit     *int64
}

// Create creates a new Product, raising ProductCreated.
func Create(p CreateProductParams) (*Product, error) {
	if err := validateCreate(p); err != nil {
		return nil, err
	}

	pr := &Product{}
	pr.SetID(p.ID)

	evt := ProductCreated{
		BaseEvent:             domain.BaseEvent{AggID: p.ID},
		ProductCode:           p.ProductCode,
		ProductName:           p.ProductName,
		ProductType:           p.ProductType,
		Currency:              p.Currency,
		Description:           p.Description,
		MinKYCTier:            p.MinKYCTier,
		EligibleCustomerTypes: p.EligibleCustomerTypes,
		MinOpeningBalance:     p.MinOpeningBalance,
		MinOperatingBalance:   p.MinOperatingBalance,
		MaxBalance:            p.MaxBalance,
		DailyDebitLimit:       p.DailyDebitLimit,
		SingleTxnLimit:        p.SingleTxnLimit,
		MonthlyDebitLimit:     p.MonthlyDebitLimit,
		OccurredAt:            time.Now().UTC(),
	}

	pr.apply(evt)
	pr.RaiseEvent(evt)
	return pr, nil
}

// Activate transitions an INACTIVE product back to ACTIVE.
func (p *Product) Activate() error {
	if p.Status == ProductActive {
		return errors.New(errors.CodeValidation, "product is already active")
	}
	if p.Status == ProductDiscontinued {
		return errors.New(errors.CodeValidation, "cannot activate a discontinued product")
	}

	evt := ProductActivated{BaseEvent: domain.BaseEvent{AggID: p.ID()}, OccurredAt: time.Now().UTC()}
	p.apply(evt)
	p.RaiseEvent(evt)
	return nil
}

// Deactivate transitions an ACTIVE product to INACTIVE — it stops accepting
// new account openings but existing accounts are unaffected.
func (p *Product) Deactivate() error {
	if p.Status == ProductInactive {
		return errors.New(errors.CodeValidation, "product is already inactive")
	}
	if p.Status == ProductDiscontinued {
		return errors.New(errors.CodeValidation, "cannot deactivate a discontinued product")
	}

	evt := ProductDeactivated{BaseEvent: domain.BaseEvent{AggID: p.ID()}, OccurredAt: time.Now().UTC()}
	p.apply(evt)
	p.RaiseEvent(evt)
	return nil
}

// Discontinue permanently retires a product. Terminal — cannot be reversed.
func (p *Product) Discontinue() error {
	if p.Status == ProductDiscontinued {
		return errors.New(errors.CodeValidation, "product is already discontinued")
	}

	evt := EvtProductDiscontinued{BaseEvent: domain.BaseEvent{AggID: p.ID()}, OccurredAt: time.Now().UTC()}
	p.apply(evt)
	p.RaiseEvent(evt)
	return nil
}

// Apply reconstitutes state from events (called by the repository when replaying a stream).
func (p *Product) Apply(evt domain.Event) { p.apply(evt) }

func (p *Product) apply(evt domain.Event) {
	switch e := evt.(type) {
	case ProductCreated:
		p.onProductCreated(e)
	case ProductActivated:
		p.onProductActivated(e)
	case ProductDeactivated:
		p.onProductDeactivated(e)
	case EvtProductDiscontinued:
		p.onProductDiscontinued(e)
	}
}

func (p *Product) onProductCreated(e ProductCreated) {
	p.SetID(e.AggID)
	p.ProductCode = e.ProductCode
	p.ProductName = e.ProductName
	p.ProductType = e.ProductType
	p.Currency = e.Currency
	p.Description = e.Description
	p.MinKYCTier = e.MinKYCTier
	p.EligibleCustomerTypes = e.EligibleCustomerTypes
	p.MinOpeningBalance = e.MinOpeningBalance
	p.MinOperatingBalance = e.MinOperatingBalance
	p.MaxBalance = e.MaxBalance
	p.DailyDebitLimit = e.DailyDebitLimit
	p.SingleTxnLimit = e.SingleTxnLimit
	p.MonthlyDebitLimit = e.MonthlyDebitLimit
	p.Status = ProductActive
	p.CreatedAt = e.OccurredAt
	p.UpdatedAt = e.OccurredAt
}

func (p *Product) onProductActivated(e ProductActivated) {
	p.Status = ProductActive
	p.UpdatedAt = e.OccurredAt
}

func (p *Product) onProductDeactivated(e ProductDeactivated) {
	p.Status = ProductInactive
	p.UpdatedAt = e.OccurredAt
}

func (p *Product) onProductDiscontinued(e EvtProductDiscontinued) {
	p.Status = ProductDiscontinued
	p.UpdatedAt = e.OccurredAt
}

func validateCreate(p CreateProductParams) error {
	if p.ID == uuid.Nil {
		return errors.New(errors.CodeValidation, "product ID is required")
	}
	if p.ProductCode == "" {
		return errors.New(errors.CodeValidation, "product code is required")
	}
	if p.ProductName == "" {
		return errors.New(errors.CodeValidation, "product name is required")
	}
	if !p.ProductType.Valid() {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid product type: %s", p.ProductType))
	}
	if p.Currency == "" {
		return errors.New(errors.CodeValidation, "currency is required")
	}
	if p.MinKYCTier < 0 {
		return errors.New(errors.CodeValidation, "min KYC tier cannot be negative")
	}
	if len(p.EligibleCustomerTypes) == 0 {
		return errors.New(errors.CodeValidation, "at least one eligible customer type is required")
	}
	for _, ct := range p.EligibleCustomerTypes {
		if !CustomerType(ct).Valid() {
			return errors.New(errors.CodeValidation, fmt.Sprintf("invalid eligible customer type: %s", ct))
		}
	}
	if p.MinOpeningBalance < 0 {
		return errors.New(errors.CodeValidation, "min opening balance cannot be negative")
	}
	if p.MinOperatingBalance < 0 {
		return errors.New(errors.CodeValidation, "min operating balance cannot be negative")
	}
	return nil
}

package aggregate

import (
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/google/uuid"
)

type CustomerType string

const (
	CustomerTypeIndividual CustomerType = "INDIVIDUAL"
	CustomerTypeCorporate  CustomerType = "CORPORATE"
)

type KYCStatus string

const (
	KYCPending     KYCStatus = "PENDING"
	KYCVerified    KYCStatus = "VERIFIED"
	KYCRejected    KYCStatus = "REJECTED"
	KYCExpired     KYCStatus = "EXPIRED"
	KYCUnderReview KYCStatus = "UNDER_REVIEW"
)

type CustomerStatus string

const (
	CustomerActive    CustomerStatus = "ACTIVE"
	CustomerFrozen    CustomerStatus = "FROZEN"
	CustomerClosed    CustomerStatus = "CLOSED"
	CustomerSuspended CustomerStatus = "SUSPENDED"
)

type Customer struct {
	domain.AggregateRoot

	CIFNumber    string
	Type         CustomerType
	Status       CustomerStatus
	KYCStatus    KYCStatus
	KYCTier      int8
	RiskRating   string
	PEPFlag      bool
	SanctionFlag bool

	FirstName   string
	LastName    string
	MiddleName  string
	DateOfBirth *time.Time
	Nationality string

	CompanyName        string
	RegistrationNumber string
	TaxID              string

	CreatedAt time.Time
	UpdatedAt time.Time
}

type CreateCustomerParams struct {
	ID                 uuid.UUID
	CIFNumber          string
	Type               CustomerType
	FirstName          string
	LastName           string
	MiddleName         string
	DateOfBirth        *time.Time
	Nationality        string
	CompanyName        string
	RegistrationNumber string
	TaxID              string
}

func Create(p CreateCustomerParams) (*Customer, error) {
	if err := validateCreate(p); err != nil {
		return nil, err
	}

	c := &Customer{}
	c.SetID(p.ID)

	evt := CustomerCreated{
		BaseEvent:          domain.BaseEvent{AggID: p.ID},
		CIFNumber:          p.CIFNumber,
		Type:               p.Type,
		FirstName:          p.FirstName,
		LastName:           p.LastName,
		MiddleName:         p.MiddleName,
		DateOfBirth:        p.DateOfBirth,
		Nationality:        p.Nationality,
		CompanyName:        p.CompanyName,
		RegistrationNumber: p.RegistrationNumber,
		TaxID:              p.TaxID,
		OccurredAt:         time.Now().UTC(),
	}

	c.apply(evt)
	c.RaiseEvent(evt)
	return c, nil
}

func (c *Customer) UpdateKYCStatus(status KYCStatus, tier int8) error {
	if c.Status == CustomerClosed {
		return errors.New(errors.CodeAccountClosed, "cannot update KYC on closed customer")
	}
	if tier < 1 || tier > 3 {
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid KYC tier: %d (must be 1–3)", tier))
	}

	evt := KYCStatusUpdated{
		BaseEvent:  domain.BaseEvent{AggID: c.ID()},
		KYCStatus:  status,
		KYCTier:    tier,
		OccurredAt: time.Now().UTC(),
	}
	c.apply(evt)
	c.RaiseEvent(evt)
	return nil
}

func (c *Customer) Freeze(reason string) error {
	if c.Status == CustomerFrozen {
		return errors.New(errors.CodeValidation, "customer is already frozen")
	}
	if c.Status == CustomerClosed {
		return errors.New(errors.CodeAccountClosed, "cannot freeze a closed customer")
	}

	evt := EvtCustomerFrozen{
		BaseEvent:  domain.BaseEvent{AggID: c.ID()},
		Reason:     reason,
		OccurredAt: time.Now().UTC(),
	}
	c.apply(evt)
	c.RaiseEvent(evt)
	return nil
}

func (c *Customer) Unfreeze() error {
	if c.Status != CustomerFrozen {
		return errors.New(errors.CodeValidation, "customer is not frozen")
	}

	evt := EvtCustomerUnfrozen{
		BaseEvent:  domain.BaseEvent{AggID: c.ID()},
		OccurredAt: time.Now().UTC(),
	}
	c.apply(evt)
	c.RaiseEvent(evt)
	return nil
}

func (c *Customer) Apply(evt domain.Event) { c.apply(evt) }

func (c *Customer) apply(evt domain.Event) {
	switch e := evt.(type) {
	case CustomerCreated:
		c.onCustomerCreated(e)
	case KYCStatusUpdated:
		c.onKYCStatusUpdated(e)
	case EvtCustomerFrozen:
		c.onCustomerFrozen(e)
	case EvtCustomerUnfrozen:
		c.onCustomerUnfrozen(e)
	}
}

func (c *Customer) onCustomerCreated(e CustomerCreated) {
	c.SetID(e.AggID)
	c.CIFNumber          = e.CIFNumber
	c.Type               = e.Type
	c.Status             = CustomerActive
	c.KYCStatus          = KYCPending
	c.KYCTier            = 1
	c.RiskRating         = "LOW"
	c.FirstName          = e.FirstName
	c.LastName           = e.LastName
	c.MiddleName         = e.MiddleName
	c.DateOfBirth        = e.DateOfBirth
	c.Nationality        = e.Nationality
	c.CompanyName        = e.CompanyName
	c.RegistrationNumber = e.RegistrationNumber
	c.TaxID              = e.TaxID
	c.CreatedAt          = e.OccurredAt
	c.UpdatedAt          = e.OccurredAt
}

func (c *Customer) onKYCStatusUpdated(e KYCStatusUpdated) {
	c.KYCStatus = e.KYCStatus
	c.KYCTier   = e.KYCTier
	c.UpdatedAt = e.OccurredAt
}

func (c *Customer) onCustomerFrozen(e EvtCustomerFrozen) {
	c.Status    = CustomerFrozen
	c.UpdatedAt = e.OccurredAt
}

func (c *Customer) onCustomerUnfrozen(e EvtCustomerUnfrozen) {
	c.Status    = CustomerActive
	c.UpdatedAt = e.OccurredAt
}

func validateCreate(p CreateCustomerParams) error {
	if p.ID == uuid.Nil {
		return errors.New(errors.CodeValidation, "customer ID is required")
	}
	if p.CIFNumber == "" {
		return errors.New(errors.CodeValidation, "CIF number is required")
	}
	switch p.Type {
	case CustomerTypeIndividual:
		if p.FirstName == "" || p.LastName == "" {
			return errors.New(errors.CodeValidation, "individual customer requires first and last name")
		}
	case CustomerTypeCorporate:
		if p.CompanyName == "" {
			return errors.New(errors.CodeValidation, "corporate customer requires company name")
		}
	default:
		return errors.New(errors.CodeValidation, fmt.Sprintf("invalid customer type: %s", p.Type))
	}
	return nil
}

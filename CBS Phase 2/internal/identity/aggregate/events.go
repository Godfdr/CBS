package aggregate

import (
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/google/uuid"
)

type CustomerCreated struct {
	domain.BaseEvent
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
	OccurredAt         time.Time
}

func (e CustomerCreated) EventType() string      { return "CustomerCreated" }
func (e CustomerCreated) AggregateID() uuid.UUID { return e.AggID }

type KYCStatusUpdated struct {
	domain.BaseEvent
	KYCStatus  KYCStatus
	KYCTier    int8
	OccurredAt time.Time
}

func (e KYCStatusUpdated) EventType() string      { return "KYCStatusUpdated" }
func (e KYCStatusUpdated) AggregateID() uuid.UUID { return e.AggID }

// EvtCustomerFrozen — prefixed to avoid conflict with CustomerFrozen status constant
type EvtCustomerFrozen struct {
	domain.BaseEvent
	Reason     string
	OccurredAt time.Time
}

func (e EvtCustomerFrozen) EventType() string      { return "CustomerFrozen" }
func (e EvtCustomerFrozen) AggregateID() uuid.UUID { return e.AggID }

type EvtCustomerUnfrozen struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e EvtCustomerUnfrozen) EventType() string      { return "CustomerUnfrozen" }
func (e EvtCustomerUnfrozen) AggregateID() uuid.UUID { return e.AggID }

package aggregate

import (
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/google/uuid"
)

// ProductCreated is raised when a new product is added to the catalogue.
type ProductCreated struct {
	domain.BaseEvent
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
	OccurredAt            time.Time
}

func (e ProductCreated) EventType() string      { return "ProductCreated" }
func (e ProductCreated) AggregateID() uuid.UUID { return e.AggID }

// ProductActivated is raised when a product is (re)activated.
type ProductActivated struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e ProductActivated) EventType() string      { return "ProductActivated" }
func (e ProductActivated) AggregateID() uuid.UUID { return e.AggID }

// ProductDeactivated is raised when a product is deactivated.
type ProductDeactivated struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e ProductDeactivated) EventType() string      { return "ProductDeactivated" }
func (e ProductDeactivated) AggregateID() uuid.UUID { return e.AggID }

// EvtProductDiscontinued — prefixed to avoid conflict with the ProductDiscontinued status constant.
type EvtProductDiscontinued struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e EvtProductDiscontinued) EventType() string      { return "ProductDiscontinued" }
func (e EvtProductDiscontinued) AggregateID() uuid.UUID { return e.AggID }

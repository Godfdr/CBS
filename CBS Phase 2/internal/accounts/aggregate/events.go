package aggregate

import (
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/google/uuid"
)

// AccountOpened is raised when a new account is opened.
type AccountOpened struct {
	domain.BaseEvent
	AccountNumber   string
	CustomerID      uuid.UUID
	ProductID       uuid.UUID
	AccountType     AccountType
	Currency        string
	AccountLabel    string
	DailyDebitLimit *int64
	SingleTxnLimit  *int64
	BalanceFloor    int64
	BalanceCeiling  *int64
	OpenedBy        uuid.UUID
	OccurredAt      time.Time
}

func (e AccountOpened) EventType() string      { return "AccountOpened" }
func (e AccountOpened) AggregateID() uuid.UUID { return e.AggID }

// EvtAccountFrozen — prefixed to avoid conflict with the AccountFrozen status constant.
type EvtAccountFrozen struct {
	domain.BaseEvent
	Reason     string
	OccurredAt time.Time
}

func (e EvtAccountFrozen) EventType() string      { return "AccountFrozen" }
func (e EvtAccountFrozen) AggregateID() uuid.UUID { return e.AggID }

type EvtAccountUnfrozen struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e EvtAccountUnfrozen) EventType() string      { return "AccountUnfrozen" }
func (e EvtAccountUnfrozen) AggregateID() uuid.UUID { return e.AggID }

// AccountLimitsUpdated is raised when an account's daily/single-transaction limits change.
type AccountLimitsUpdated struct {
	domain.BaseEvent
	DailyDebitLimit *int64
	SingleTxnLimit  *int64
	OccurredAt      time.Time
}

func (e AccountLimitsUpdated) EventType() string      { return "AccountLimitsUpdated" }
func (e AccountLimitsUpdated) AggregateID() uuid.UUID { return e.AggID }

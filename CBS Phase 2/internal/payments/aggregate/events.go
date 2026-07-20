package aggregate

import (
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

// PaymentInstructed is raised when a payment is first created — outbound or inbound.
type PaymentInstructed struct {
	domain.BaseEvent
	PaymentReference          string
	Direction                 Direction
	RailType                  RailType
	AmountKobo                int64
	Currency                  money.Currency
	CustomerAccountID         uuid.UUID
	SuspenseAccountID         uuid.UUID
	CounterpartyAccountNumber string
	CounterpartyBankCode      string
	CounterpartyBankName      string
	CounterpartyName          string
	OccurredAt                time.Time
}

func (e PaymentInstructed) EventType() string      { return "PaymentInstructed" }
func (e PaymentInstructed) AggregateID() uuid.UUID { return e.AggID }

// PaymentProcessing is raised when the simulated rail begins processing.
type PaymentProcessing struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e PaymentProcessing) EventType() string      { return "PaymentProcessing" }
func (e PaymentProcessing) AggregateID() uuid.UUID { return e.AggID }

// PaymentSettled is raised when the payment completes successfully.
type PaymentSettled struct {
	domain.BaseEvent
	SettlementReference string
	OccurredAt          time.Time
}

func (e PaymentSettled) EventType() string      { return "PaymentSettled" }
func (e PaymentSettled) AggregateID() uuid.UUID { return e.AggID }

// PaymentFailed is raised when a payment cannot be completed.
type PaymentFailed struct {
	domain.BaseEvent
	FailureReason string
	FailureCode   string
	OccurredAt    time.Time
}

func (e PaymentFailed) EventType() string      { return "PaymentFailed" }
func (e PaymentFailed) AggregateID() uuid.UUID { return e.AggID }

// PaymentReturned is raised when a settled payment is returned by the counterparty bank.
type PaymentReturned struct {
	domain.BaseEvent
	Reason     string
	OccurredAt time.Time
}

func (e PaymentReturned) EventType() string      { return "PaymentReturned" }
func (e PaymentReturned) AggregateID() uuid.UUID { return e.AggID }

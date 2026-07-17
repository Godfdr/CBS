package aggregate

import (
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

// TransactionInitiated is raised when a transaction is first created.
// At this point no money has moved — entries are not yet posted.
type TransactionInitiated struct {
	domain.BaseEvent
	IdempotencyKey  string
	Type            TransactionType
	Channel         Channel
	AmountKobo      int64
	Currency        money.Currency
	DebitAccountID  uuid.UUID
	CreditAccountID uuid.UUID
	Narration       string
	Reference       string
	InitiatedBy     uuid.UUID
	OccurredAt      time.Time
}

func (e TransactionInitiated) EventType() string      { return "TransactionInitiated" }
func (e TransactionInitiated) AggregateID() uuid.UUID { return e.AggID }

// TransactionProcessing is raised when entry posting begins.
type TransactionProcessing struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e TransactionProcessing) EventType() string      { return "TransactionProcessing" }
func (e TransactionProcessing) AggregateID() uuid.UUID { return e.AggID }

// TransactionSettled is raised when both ledger entries are committed and the
// transaction is complete. This is the terminal success state.
type TransactionSettled struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e TransactionSettled) EventType() string      { return "TransactionSettled" }
func (e TransactionSettled) AggregateID() uuid.UUID { return e.AggID }

// TransactionFailed is raised when a transaction cannot be completed.
// No money has moved at this point — the transaction is safe to retry
// with a new idempotency key.
type TransactionFailed struct {
	domain.BaseEvent
	FailureReason string
	FailureCode   string
	OccurredAt    time.Time
}

func (e TransactionFailed) EventType() string      { return "TransactionFailed" }
func (e TransactionFailed) AggregateID() uuid.UUID { return e.AggID }

// TransactionReversed is raised when a settled transaction is reversed.
// A reversal creates a new transaction that offsets the original entries.
type TransactionReversed struct {
	domain.BaseEvent
	ReversalTransactionID uuid.UUID
	Reason                string
	OccurredAt            time.Time
}

func (e TransactionReversed) EventType() string      { return "TransactionReversed" }
func (e TransactionReversed) AggregateID() uuid.UUID { return e.AggID }

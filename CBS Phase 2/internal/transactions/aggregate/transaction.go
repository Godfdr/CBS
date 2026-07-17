// Package aggregate contains the Transaction aggregate.
// A Transaction is the orchestrating unit that groups two or more ledger entries
// into a single atomic, idempotent, auditable unit of money movement.
package aggregate

import (
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

// TransactionType classifies the nature of the money movement.
type TransactionType string

const (
	TypeDeposit         TransactionType = "DEPOSIT"
	TypeWithdrawal      TransactionType = "WITHDRAWAL"
	TypeTransfer        TransactionType = "TRANSFER"
	TypeFee             TransactionType = "FEE"
	TypeInterestCredit  TransactionType = "INTEREST_CREDIT"
	TypeReversal        TransactionType = "REVERSAL"
)

// TransactionStatus is the lifecycle state of a transaction.
type TransactionStatus string

const (
	StatusPending    TransactionStatus = "PENDING"
	StatusProcessing TransactionStatus = "PROCESSING"
	StatusSettled    TransactionStatus = "SETTLED"
	StatusFailed     TransactionStatus = "FAILED"
	StatusReversed   TransactionStatus = "REVERSED"
)

// Channel is the originating channel of the transaction request.
type Channel string

const (
	ChannelAPI       Channel = "API"
	ChannelDashboard Channel = "DASHBOARD"
	ChannelSystem    Channel = "SYSTEM"
	ChannelBatch     Channel = "BATCH"
)

// Transaction is the root aggregate for the Transactions bounded context.
// It orchestrates all money movement — deposits, withdrawals, transfers, fees.
// Every transaction produces exactly two balanced ledger entries (debit + credit).
type Transaction struct {
	domain.AggregateRoot

	IdempotencyKey  string
	Type            TransactionType
	Status          TransactionStatus
	Channel         Channel

	// Money
	AmountKobo int64
	Currency   money.Currency

	// Parties
	DebitAccountID  uuid.UUID  // account being debited
	CreditAccountID uuid.UUID  // account being credited

	// Reversal linkage
	IsReversal  bool
	ReversalOf  *uuid.UUID
	ReversedBy  *uuid.UUID

	// Metadata
	Narration  string
	Reference  string
	InitiatedBy uuid.UUID
	Metadata   map[string]string

	// Timestamps
	InitiatedAt  time.Time
	ProcessingAt *time.Time
	SettledAt    *time.Time
	FailedAt     *time.Time

	FailureReason string
	FailureCode   string
}

// ── Construction ──────────────────────────────────────────────────────────────

// InitiateDepositParams holds the data to initiate a deposit transaction.
type InitiateDepositParams struct {
	ID              uuid.UUID
	IdempotencyKey  string
	CreditAccountID uuid.UUID  // customer account receiving the deposit
	DebitAccountID  uuid.UUID  // system cash suspense account
	AmountKobo      int64
	Currency        money.Currency
	Narration       string
	Reference       string
	InitiatedBy     uuid.UUID
	Channel         Channel
}

// InitiateDeposit creates a new deposit transaction aggregate.
func InitiateDeposit(p InitiateDepositParams) (*Transaction, error) {
	if err := validateInitiate(p.ID, p.IdempotencyKey, p.AmountKobo, p.DebitAccountID, p.CreditAccountID); err != nil {
		return nil, err
	}

	t := &Transaction{}
	t.SetID(p.ID)

	evt := TransactionInitiated{
		BaseEvent:       domain.BaseEvent{AggID: p.ID},
		IdempotencyKey:  p.IdempotencyKey,
		Type:            TypeDeposit,
		AmountKobo:      p.AmountKobo,
		Currency:        p.Currency,
		DebitAccountID:  p.DebitAccountID,
		CreditAccountID: p.CreditAccountID,
		Narration:       p.Narration,
		Reference:       p.Reference,
		InitiatedBy:     p.InitiatedBy,
		Channel:         p.Channel,
		OccurredAt:      time.Now().UTC(),
	}
	t.apply(evt)
	t.RaiseEvent(evt)
	return t, nil
}

// InitiateWithdrawalParams holds the data to initiate a withdrawal transaction.
type InitiateWithdrawalParams struct {
	ID              uuid.UUID
	IdempotencyKey  string
	DebitAccountID  uuid.UUID  // customer account being debited
	CreditAccountID uuid.UUID  // system cash suspense account
	AmountKobo      int64
	Currency        money.Currency
	Narration       string
	Reference       string
	InitiatedBy     uuid.UUID
	Channel         Channel
}

// InitiateWithdrawal creates a new withdrawal transaction aggregate.
func InitiateWithdrawal(p InitiateWithdrawalParams) (*Transaction, error) {
	if err := validateInitiate(p.ID, p.IdempotencyKey, p.AmountKobo, p.DebitAccountID, p.CreditAccountID); err != nil {
		return nil, err
	}

	t := &Transaction{}
	t.SetID(p.ID)

	evt := TransactionInitiated{
		BaseEvent:       domain.BaseEvent{AggID: p.ID},
		IdempotencyKey:  p.IdempotencyKey,
		Type:            TypeWithdrawal,
		AmountKobo:      p.AmountKobo,
		Currency:        p.Currency,
		DebitAccountID:  p.DebitAccountID,
		CreditAccountID: p.CreditAccountID,
		Narration:       p.Narration,
		Reference:       p.Reference,
		InitiatedBy:     p.InitiatedBy,
		Channel:         p.Channel,
		OccurredAt:      time.Now().UTC(),
	}
	t.apply(evt)
	t.RaiseEvent(evt)
	return t, nil
}

// InitiateTransferParams holds the data to initiate a transfer between two accounts.
type InitiateTransferParams struct {
	ID              uuid.UUID
	IdempotencyKey  string
	DebitAccountID  uuid.UUID  // sender
	CreditAccountID uuid.UUID  // receiver
	AmountKobo      int64
	Currency        money.Currency
	Narration       string
	Reference       string
	InitiatedBy     uuid.UUID
	Channel         Channel
}

// InitiateTransfer creates a new transfer transaction aggregate.
func InitiateTransfer(p InitiateTransferParams) (*Transaction, error) {
	if err := validateInitiate(p.ID, p.IdempotencyKey, p.AmountKobo, p.DebitAccountID, p.CreditAccountID); err != nil {
		return nil, err
	}
	if p.DebitAccountID == p.CreditAccountID {
		return nil, errors.New(errors.CodeValidation, "sender and receiver accounts must differ")
	}

	t := &Transaction{}
	t.SetID(p.ID)

	evt := TransactionInitiated{
		BaseEvent:       domain.BaseEvent{AggID: p.ID},
		IdempotencyKey:  p.IdempotencyKey,
		Type:            TypeTransfer,
		AmountKobo:      p.AmountKobo,
		Currency:        p.Currency,
		DebitAccountID:  p.DebitAccountID,
		CreditAccountID: p.CreditAccountID,
		Narration:       p.Narration,
		Reference:       p.Reference,
		InitiatedBy:     p.InitiatedBy,
		Channel:         p.Channel,
		OccurredAt:      time.Now().UTC(),
	}
	t.apply(evt)
	t.RaiseEvent(evt)
	return t, nil
}

// ── State transitions ─────────────────────────────────────────────────────────

// MarkProcessing transitions the transaction to PROCESSING.
func (t *Transaction) MarkProcessing() error {
	if t.Status != StatusPending {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot mark PROCESSING from status %s", t.Status))
	}
	now := time.Now().UTC()
	evt := TransactionProcessing{
		BaseEvent:  domain.BaseEvent{AggID: t.ID()},
		OccurredAt: now,
	}
	t.apply(evt)
	t.RaiseEvent(evt)
	return nil
}

// Settle marks the transaction as fully settled.
// Called once both ledger entries are successfully posted and committed.
func (t *Transaction) Settle() error {
	if t.Status != StatusProcessing {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot settle from status %s — must be PROCESSING", t.Status))
	}
	now := time.Now().UTC()
	evt := TransactionSettled{
		BaseEvent:  domain.BaseEvent{AggID: t.ID()},
		OccurredAt: now,
	}
	t.apply(evt)
	t.RaiseEvent(evt)
	return nil
}

// Fail marks the transaction as failed. No money has moved.
func (t *Transaction) Fail(reason, code string) error {
	if t.Status == StatusSettled || t.Status == StatusReversed {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot fail a %s transaction", t.Status))
	}
	now := time.Now().UTC()
	evt := TransactionFailed{
		BaseEvent:     domain.BaseEvent{AggID: t.ID()},
		FailureReason: reason,
		FailureCode:   code,
		OccurredAt:    now,
	}
	t.apply(evt)
	t.RaiseEvent(evt)
	return nil
}

// ── Event application ─────────────────────────────────────────────────────────

func (t *Transaction) Apply(evt domain.Event) { t.apply(evt) }

func (t *Transaction) apply(evt domain.Event) {
	switch e := evt.(type) {
	case TransactionInitiated:
		t.onInitiated(e)
	case TransactionProcessing:
		t.onProcessing(e)
	case TransactionSettled:
		t.onSettled(e)
	case TransactionFailed:
		t.onFailed(e)
	}
}

func (t *Transaction) onInitiated(e TransactionInitiated) {
	t.SetID(e.AggID)
	t.IdempotencyKey  = e.IdempotencyKey
	t.Type            = e.Type
	t.Status          = StatusPending
	t.Channel         = e.Channel
	t.AmountKobo      = e.AmountKobo
	t.Currency        = e.Currency
	t.DebitAccountID  = e.DebitAccountID
	t.CreditAccountID = e.CreditAccountID
	t.Narration       = e.Narration
	t.Reference       = e.Reference
	t.InitiatedBy     = e.InitiatedBy
	t.InitiatedAt     = e.OccurredAt
}

func (t *Transaction) onProcessing(e TransactionProcessing) {
	t.Status       = StatusProcessing
	t.ProcessingAt = &e.OccurredAt
}

func (t *Transaction) onSettled(e TransactionSettled) {
	t.Status    = StatusSettled
	t.SettledAt = &e.OccurredAt
}

func (t *Transaction) onFailed(e TransactionFailed) {
	t.Status        = StatusFailed
	t.FailedAt      = &e.OccurredAt
	t.FailureReason = e.FailureReason
	t.FailureCode   = e.FailureCode
}

// ── Validation ────────────────────────────────────────────────────────────────

func validateInitiate(id uuid.UUID, idempotencyKey string, amountKobo int64, debit, credit uuid.UUID) error {
	if id == uuid.Nil {
		return errors.New(errors.CodeValidation, "transaction ID is required")
	}
	if idempotencyKey == "" {
		return errors.New(errors.CodeValidation, "idempotency key is required — all transactions must be idempotent")
	}
	if amountKobo <= 0 {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("amount must be greater than zero, got %d kobo", amountKobo))
	}
	if debit == uuid.Nil {
		return errors.New(errors.CodeValidation, "debit account ID is required")
	}
	if credit == uuid.Nil {
		return errors.New(errors.CodeValidation, "credit account ID is required")
	}
	return nil
}

// Package aggregate contains the Payment aggregate for interbank rail simulation.
// A Payment represents money moving between our bank and an external bank,
// modelled with the same nostro/vostro suspense mechanics real NIP/RTGS rails use.
package aggregate

import (
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

// Direction indicates whether money is leaving or entering our bank.
type Direction string

const (
	Outbound Direction = "OUTBOUND" // customer sending money to another bank
	Inbound  Direction = "INBOUND"  // customer receiving money from another bank
)

// RailType identifies which simulated payment rail is being used.
type RailType string

const (
	RailNIPSimulated  RailType = "NIP_SIMULATED"
	RailRTGSSimulated RailType = "RTGS_SIMULATED"
	RailInternal      RailType = "INTERNAL"
)

// PaymentStatus is the lifecycle state of a payment.
type PaymentStatus string

const (
	StatusInstructed PaymentStatus = "INSTRUCTED" // payment created, not yet processing
	StatusProcessing PaymentStatus = "PROCESSING" // in flight on the simulated rail
	StatusSettled    PaymentStatus = "SETTLED"    // confirmed complete
	StatusFailed     PaymentStatus = "FAILED"     // could not complete
	StatusReturned   PaymentStatus = "RETURNED"   // receiving bank rejected/returned funds
)

// Payment is the root aggregate for the Payments bounded context.
// It orchestrates interbank money movement through suspense (nostro/vostro) accounts,
// simulating the same mechanics as a real NIBSS NIP integration.
type Payment struct {
	domain.AggregateRoot

	PaymentReference    string
	SettlementReference string // populated once settled — mimics a NIP session ID

	Direction Direction
	RailType  RailType
	Status    PaymentStatus

	AmountKobo int64
	Currency   money.Currency

	// Our side
	CustomerAccountID   uuid.UUID
	SuspenseAccountID   uuid.UUID // nostro (outbound) or vostro (inbound)
	LinkedTransactionID uuid.UUID

	// Counterparty — external, may not exist in our system
	CounterpartyAccountNumber string
	CounterpartyBankCode      string
	CounterpartyBankName      string
	CounterpartyName          string

	FailureReason string
	FailureCode   string

	InstructedAt time.Time
	ProcessingAt *time.Time
	SettledAt    *time.Time
	FailedAt     *time.Time
}

// ── Outbound payment ─────────────────────────────────────────────────────────

// InstructOutboundParams holds the data to instruct an outbound interbank payment.
type InstructOutboundParams struct {
	ID                        uuid.UUID
	PaymentReference          string
	CustomerAccountID         uuid.UUID
	SuspenseAccountID         uuid.UUID // our nostro account
	AmountKobo                int64
	Currency                  money.Currency
	CounterpartyAccountNumber string
	CounterpartyBankCode      string
	CounterpartyBankName      string
	CounterpartyName          string
	RailType                  RailType
}

// InstructOutbound creates a new outbound payment aggregate.
// This represents a customer sending money to an account at another bank.
func InstructOutbound(p InstructOutboundParams) (*Payment, error) {
	if err := validateInstruct(p.ID, p.PaymentReference, p.AmountKobo, p.CustomerAccountID); err != nil {
		return nil, err
	}
	if p.CounterpartyAccountNumber == "" {
		return nil, errors.New(errors.CodeValidation, "counterparty account number is required")
	}
	if p.CounterpartyBankCode == "" {
		return nil, errors.New(errors.CodeValidation, "counterparty bank code is required")
	}

	rail := p.RailType
	if rail == "" {
		rail = RailNIPSimulated
	}

	pay := &Payment{}
	pay.SetID(p.ID)

	evt := PaymentInstructed{
		BaseEvent:                 domain.BaseEvent{AggID: p.ID},
		PaymentReference:          p.PaymentReference,
		Direction:                 Outbound,
		RailType:                  rail,
		AmountKobo:                p.AmountKobo,
		Currency:                  p.Currency,
		CustomerAccountID:         p.CustomerAccountID,
		SuspenseAccountID:         p.SuspenseAccountID,
		CounterpartyAccountNumber: p.CounterpartyAccountNumber,
		CounterpartyBankCode:      p.CounterpartyBankCode,
		CounterpartyBankName:      p.CounterpartyBankName,
		CounterpartyName:          p.CounterpartyName,
		OccurredAt:                time.Now().UTC(),
	}
	pay.apply(evt)
	pay.RaiseEvent(evt)
	return pay, nil
}

// ── Inbound payment ───────────────────────────────────────────────────────────

// InstructInboundParams holds the data for a simulated inbound payment arriving
// from another bank. In production this would be triggered by a webhook from
// the real payment rail; here it is triggered by our simulation endpoint.
type InstructInboundParams struct {
	ID                        uuid.UUID
	PaymentReference          string
	CustomerAccountID         uuid.UUID // our customer receiving funds
	SuspenseAccountID         uuid.UUID // our vostro account for the sending bank
	AmountKobo                int64
	Currency                  money.Currency
	CounterpartyAccountNumber string
	CounterpartyBankCode      string
	CounterpartyBankName      string
	CounterpartyName          string
	RailType                  RailType
}

// InstructInbound creates a new inbound payment aggregate.
func InstructInbound(p InstructInboundParams) (*Payment, error) {
	if err := validateInstruct(p.ID, p.PaymentReference, p.AmountKobo, p.CustomerAccountID); err != nil {
		return nil, err
	}

	rail := p.RailType
	if rail == "" {
		rail = RailNIPSimulated
	}

	pay := &Payment{}
	pay.SetID(p.ID)

	evt := PaymentInstructed{
		BaseEvent:                 domain.BaseEvent{AggID: p.ID},
		PaymentReference:          p.PaymentReference,
		Direction:                 Inbound,
		RailType:                  rail,
		AmountKobo:                p.AmountKobo,
		Currency:                  p.Currency,
		CustomerAccountID:         p.CustomerAccountID,
		SuspenseAccountID:         p.SuspenseAccountID,
		CounterpartyAccountNumber: p.CounterpartyAccountNumber,
		CounterpartyBankCode:      p.CounterpartyBankCode,
		CounterpartyBankName:      p.CounterpartyBankName,
		CounterpartyName:          p.CounterpartyName,
		OccurredAt:                time.Now().UTC(),
	}
	pay.apply(evt)
	pay.RaiseEvent(evt)
	return pay, nil
}

// ── State transitions ─────────────────────────────────────────────────────────

// MarkProcessing transitions the payment to PROCESSING — the simulated rail has
// accepted the instruction and is "in flight".
func (p *Payment) MarkProcessing() error {
	if p.Status != StatusInstructed {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot mark PROCESSING from status %s", p.Status))
	}
	now := time.Now().UTC()
	evt := PaymentProcessing{BaseEvent: domain.BaseEvent{AggID: p.ID()}, OccurredAt: now}
	p.apply(evt)
	p.RaiseEvent(evt)
	return nil
}

// Settle marks the payment as settled with a generated settlement reference,
// mimicking the session ID a real NIP transaction would return.
func (p *Payment) Settle(settlementReference string) error {
	if p.Status != StatusProcessing {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot settle from status %s — must be PROCESSING", p.Status))
	}
	now := time.Now().UTC()
	evt := PaymentSettled{
		BaseEvent:           domain.BaseEvent{AggID: p.ID()},
		SettlementReference: settlementReference,
		OccurredAt:          now,
	}
	p.apply(evt)
	p.RaiseEvent(evt)
	return nil
}

// Fail marks the payment as failed. No money has moved on our side beyond
// the initial suspense entry, which must be reversed by the caller.
func (p *Payment) Fail(reason, code string) error {
	if p.Status == StatusSettled || p.Status == StatusReturned {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot fail a %s payment", p.Status))
	}
	now := time.Now().UTC()
	evt := PaymentFailed{
		BaseEvent:     domain.BaseEvent{AggID: p.ID()},
		FailureReason: reason,
		FailureCode:   code,
		OccurredAt:    now,
	}
	p.apply(evt)
	p.RaiseEvent(evt)
	return nil
}

// Return marks a settled payment as returned by the receiving bank —
// e.g. account does not exist, account frozen at the receiving bank, etc.
func (p *Payment) Return(reason string) error {
	if p.Status != StatusSettled {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot return a payment in status %s — must be SETTLED", p.Status))
	}
	now := time.Now().UTC()
	evt := PaymentReturned{
		BaseEvent:  domain.BaseEvent{AggID: p.ID()},
		Reason:     reason,
		OccurredAt: now,
	}
	p.apply(evt)
	p.RaiseEvent(evt)
	return nil
}

// ── Event application ─────────────────────────────────────────────────────────

func (p *Payment) Apply(evt domain.Event) { p.apply(evt) }

func (p *Payment) apply(evt domain.Event) {
	switch e := evt.(type) {
	case PaymentInstructed:
		p.onInstructed(e)
	case PaymentProcessing:
		p.onProcessing(e)
	case PaymentSettled:
		p.onSettled(e)
	case PaymentFailed:
		p.onFailed(e)
	case PaymentReturned:
		p.onReturned(e)
	}
}

func (p *Payment) onInstructed(e PaymentInstructed) {
	p.SetID(e.AggID)
	p.PaymentReference = e.PaymentReference
	p.Direction = e.Direction
	p.RailType = e.RailType
	p.Status = StatusInstructed
	p.AmountKobo = e.AmountKobo
	p.Currency = e.Currency
	p.CustomerAccountID = e.CustomerAccountID
	p.SuspenseAccountID = e.SuspenseAccountID
	p.CounterpartyAccountNumber = e.CounterpartyAccountNumber
	p.CounterpartyBankCode = e.CounterpartyBankCode
	p.CounterpartyBankName = e.CounterpartyBankName
	p.CounterpartyName = e.CounterpartyName
	p.InstructedAt = e.OccurredAt
}

func (p *Payment) onProcessing(e PaymentProcessing) {
	p.Status = StatusProcessing
	p.ProcessingAt = &e.OccurredAt
}

func (p *Payment) onSettled(e PaymentSettled) {
	p.Status = StatusSettled
	p.SettlementReference = e.SettlementReference
	p.SettledAt = &e.OccurredAt
}

func (p *Payment) onFailed(e PaymentFailed) {
	p.Status = StatusFailed
	p.FailedAt = &e.OccurredAt
	p.FailureReason = e.FailureReason
	p.FailureCode = e.FailureCode
}

func (p *Payment) onReturned(e PaymentReturned) {
	p.Status = StatusReturned
	p.FailureReason = e.Reason
}

// ── Validation ────────────────────────────────────────────────────────────────

func validateInstruct(id uuid.UUID, ref string, amountKobo int64, customerAcctID uuid.UUID) error {
	if id == uuid.Nil {
		return errors.New(errors.CodeValidation, "payment ID is required")
	}
	if ref == "" {
		return errors.New(errors.CodeValidation, "payment reference is required")
	}
	if amountKobo <= 0 {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("amount must be greater than zero, got %d kobo", amountKobo))
	}
	if customerAcctID == uuid.Nil {
		return errors.New(errors.CodeValidation, "customer account ID is required")
	}
	return nil
}

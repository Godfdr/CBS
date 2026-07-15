// Package aggregate contains the LedgerEntry aggregate.
// LedgerEntries are immutable once settled. Corrections are reversal entries only.
package aggregate

import (
	"fmt"
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/shared/money"
	"github.com/google/uuid"
)

// Direction represents debit or credit.
type Direction string

const (
	Debit  Direction = "DEBIT"
	Credit Direction = "CREDIT"
)

// EntryStatus represents the settlement state of a ledger entry.
type EntryStatus string

const (
	EntryPending  EntryStatus = "PENDING"
	EntrySettled  EntryStatus = "SETTLED"
	EntryReversed EntryStatus = "REVERSED"
	EntryFailed   EntryStatus = "FAILED"
)

// LedgerEntry is the atomic unit of financial truth.
// Once SETTLED it is immutable — never UPDATE or DELETE in the database.
type LedgerEntry struct {
	domain.AggregateRoot

	TransactionID uuid.UUID
	AccountID     uuid.UUID
	Direction     Direction
	Amount        money.Money // in kobo — never a float
	ValueDate     time.Time  // effective date for interest
	PostingDate   time.Time  // when the system posted this entry
	Status        EntryStatus
	Description   string
	Reference     string
	EntryCode     string
	IsReversal    bool
	ReversalOf    *uuid.UUID // points to original entry if this is a reversal
	PostedBy      uuid.UUID
	EventID       uuid.UUID
}

// EntryPair is two balanced entries (debit + credit) that form a valid double-entry posting.
// The total debits must equal the total credits — enforced in NewEntryPair.
type EntryPair struct {
	Debit  *LedgerEntry
	Credit *LedgerEntry
}

// NewEntryParams holds the data for a single ledger entry.
type NewEntryParams struct {
	ID            uuid.UUID
	TransactionID uuid.UUID
	AccountID     uuid.UUID
	Direction     Direction
	Amount        money.Money
	ValueDate     time.Time
	Description   string
	Reference     string
	EntryCode     string
	PostedBy      uuid.UUID
	IsReversal    bool
	ReversalOf    *uuid.UUID
}

// NewEntryPair creates a balanced debit/credit entry pair.
// Enforces the fundamental invariant: debit amount == credit amount.
func NewEntryPair(debit, credit NewEntryParams) (*EntryPair, error) {
	if debit.Direction != Debit {
		return nil, errors.New(errors.CodeValidation, "first entry must be DEBIT")
	}
	if credit.Direction != Credit {
		return nil, errors.New(errors.CodeValidation, "second entry must be CREDIT")
	}
	if !debit.Amount.Equal(credit.Amount) {
		return nil, errors.New(errors.CodeImbalancedEntries,
			fmt.Sprintf("debit %s != credit %s — ledger would be unbalanced",
				debit.Amount, credit.Amount))
	}
	if debit.Amount.IsZero() {
		return nil, errors.New(errors.CodeValidation, "entry amount cannot be zero")
	}
	if debit.AccountID == credit.AccountID {
		return nil, errors.New(errors.CodeValidation, "debit and credit accounts must differ")
	}

	now := time.Now().UTC()
	d := newEntry(debit, now)
	c := newEntry(credit, now)

	d.RaiseEvent(EntryPosted{BaseEvent: domain.BaseEvent{AggID: d.ID()}, Entry: *d, OccurredAt: now})
	c.RaiseEvent(EntryPosted{BaseEvent: domain.BaseEvent{AggID: c.ID()}, Entry: *c, OccurredAt: now})

	return &EntryPair{Debit: d, Credit: c}, nil
}

func newEntry(p NewEntryParams, now time.Time) *LedgerEntry {
	e := &LedgerEntry{
		TransactionID: p.TransactionID,
		AccountID:     p.AccountID,
		Direction:     p.Direction,
		Amount:        p.Amount,
		ValueDate:     p.ValueDate,
		PostingDate:   now,
		Status:        EntryPending,
		Description:   p.Description,
		Reference:     p.Reference,
		EntryCode:     p.EntryCode,
		PostedBy:      p.PostedBy,
		IsReversal:    p.IsReversal,
		ReversalOf:    p.ReversalOf,
		EventID:       uuid.New(),
	}
	e.SetID(p.ID)
	return e
}

// Settle marks the entry as settled. Called once the transaction commits successfully.
func (e *LedgerEntry) Settle() error {
	if e.Status != EntryPending {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot settle entry in status %s", e.Status))
	}
	if e.IsReversal {
		// The balance/trial-balance views only sum status='SETTLED' entries.
		// A reversal corrects the ledger by moving the ORIGINAL entry to
		// REVERSED (excluding it from those sums) — the reversal entry itself
		// is an audit-trail record only. Settling it too would apply the
		// correction a second time.
		return errors.New(errors.CodeValidation, "reversal entries are audit records and cannot be settled")
	}
	now := time.Now().UTC()
	e.Status = EntrySettled
	e.RaiseEvent(EntrySettled_{
		BaseEvent:  domain.BaseEvent{AggID: e.ID()},
		OccurredAt: now,
	})
	return nil
}

// Reverse marks a settled entry as REVERSED, removing it from the
// SETTLED-only balance and trial-balance views. reversedBy is the ID of the
// audit-trail reversal entry created alongside this state change.
func (e *LedgerEntry) Reverse(reversedBy uuid.UUID) error {
	if e.Status != EntrySettled {
		return errors.New(errors.CodeValidation,
			fmt.Sprintf("cannot reverse entry in status %s", e.Status))
	}
	if e.IsReversal {
		return errors.New(errors.CodeValidation, "cannot reverse a reversal entry")
	}
	now := time.Now().UTC()
	e.Status = EntryReversed
	e.RaiseEvent(EntryReversed_{
		BaseEvent:  domain.BaseEvent{AggID: e.ID()},
		ReversedBy: reversedBy,
		OccurredAt: now,
	})
	return nil
}

// Apply reconstitutes state from events (called by the projection engine).
func (e *LedgerEntry) Apply(evt domain.Event) {
	switch v := evt.(type) {
	case EntryPosted:
		*e = v.Entry
		e.SetID(v.AggID) // Entry's embedded AggregateRoot.id doesn't survive JSON round-trip
	case EntrySettled_:
		e.Status = EntrySettled
		e.PostingDate = v.OccurredAt
	case EntryReversed_:
		e.Status = EntryReversed
	}
}

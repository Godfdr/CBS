package aggregate

import (
	"time"

	"github.com/cbs/core/internal/shared/domain"
	"github.com/google/uuid"
)

// EntryPosted is raised when a new ledger entry is created.
type EntryPosted struct {
	domain.BaseEvent
	Entry      LedgerEntry
	OccurredAt time.Time
}

func (e EntryPosted) EventType() string      { return "EntryPosted" }
func (e EntryPosted) AggregateID() uuid.UUID { return e.AggID }

// EntrySettled_ is raised when an entry transitions to SETTLED.
// (Trailing underscore avoids conflict with the EntrySettled status constant.)
type EntrySettled_ struct {
	domain.BaseEvent
	OccurredAt time.Time
}

func (e EntrySettled_) EventType() string      { return "EntrySettled" }
func (e EntrySettled_) AggregateID() uuid.UUID { return e.AggID }

// EntryReversed_ is raised when an entry is reversed by a counterpart entry.
type EntryReversed_ struct {
	domain.BaseEvent
	ReversedBy uuid.UUID // ID of the reversal entry
	OccurredAt time.Time
}

func (e EntryReversed_) EventType() string      { return "EntryReversed" }
func (e EntryReversed_) AggregateID() uuid.UUID { return e.AggID }

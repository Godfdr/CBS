// Package domain provides the base types for all domain aggregates.
package domain

import "github.com/google/uuid"

// AggregateRoot is the base type embedded in all domain aggregates.
// It tracks uncommitted events and the optimistic concurrency version.
type AggregateRoot struct {
	id              uuid.UUID
	version         int64 // current version (matches EventStoreDB stream version)
	pendingEvents   []Event
}

func (a *AggregateRoot) ID() uuid.UUID      { return a.id }
func (a *AggregateRoot) Version() int64     { return a.version }
func (a *AggregateRoot) SetID(id uuid.UUID) { a.id = id }

// SetVersion sets the version after loading from the event store.
func (a *AggregateRoot) SetVersion(v int64) { a.version = v }

// RaiseEvent records a new domain event as pending (not yet persisted).
func (a *AggregateRoot) RaiseEvent(e Event) {
	a.pendingEvents = append(a.pendingEvents, e)
	a.version++
}

// PendingEvents returns all events raised since last save.
func (a *AggregateRoot) PendingEvents() []Event { return a.pendingEvents }

// ClearPendingEvents is called after events are successfully persisted.
func (a *AggregateRoot) ClearPendingEvents() { a.pendingEvents = nil }

// Event is the base interface all domain events must implement.
type Event interface {
	EventType() string      // e.g. "CustomerCreated"
	AggregateID() uuid.UUID // the aggregate this event belongs to
}

// BaseEvent provides common fields for all domain events.
type BaseEvent struct {
	AggID uuid.UUID
}

func (b BaseEvent) AggregateID() uuid.UUID { return b.AggID }

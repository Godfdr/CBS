package repository

import (
	"context"
	"encoding/json"
	"fmt"

	esdb "github.com/EventStore/EventStore-Client-Go/v4/esdb"
	"github.com/cbs/core/internal/ledger/aggregate"
	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/eventstore"
	"github.com/google/uuid"
)

// EntryRepository handles loading and saving LedgerEntry aggregates.
// Write path: EventStoreDB (source of truth)
// Read path:  PostgreSQL (projection)
type EntryRepository struct {
	es *eventstore.Client
}

func NewEntryRepository(es *eventstore.Client) *EntryRepository {
	return &EntryRepository{es: es}
}

// Save persists all pending events from the LedgerEntry aggregate to EventStoreDB.
// Uses optimistic concurrency: if the stream has moved since we loaded it, the write fails.
func (r *EntryRepository) Save(ctx context.Context, e *aggregate.LedgerEntry) error {
	pending := e.PendingEvents()
	if len(pending) == 0 {
		return nil
	}

	streamName := eventstore.StreamName("ledger-entry", e.ID())

	var expectedVersion esdb.ExpectedRevision
	if e.Version() == int64(len(pending)) {
		expectedVersion = esdb.NoStream{}
	} else {
		expectedVersion = esdb.Revision(uint64(e.Version()) - uint64(len(pending)) - 1)
	}

	esEvents := make([]eventstore.EventData, 0, len(pending))
	for _, evt := range pending {
		esEvents = append(esEvents, eventstore.EventData{
			EventID:   uuid.New(),
			EventType: evt.EventType(),
			Data:      evt,
			Metadata: map[string]string{
				"aggregate_type": "ledger-entry",
				"aggregate_id":   e.ID().String(),
			},
		})
	}

	if err := r.es.AppendToStream(ctx, streamName, expectedVersion, esEvents); err != nil {
		if isConflict(err) {
			return errors.New(errors.CodeOptimisticLock,
				fmt.Sprintf("ledger entry %s was modified concurrently — please retry", e.ID()))
		}
		return fmt.Errorf("entry repository: append to stream: %w", err)
	}

	e.ClearPendingEvents()
	return nil
}

// GetByID loads a LedgerEntry aggregate by replaying its event stream.
func (r *EntryRepository) GetByID(ctx context.Context, id uuid.UUID) (*aggregate.LedgerEntry, error) {
	streamName := eventstore.StreamName("ledger-entry", id)
	rawEvents, err := r.es.ReadStream(ctx, streamName)
	if err != nil {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("ledger entry %s not found", id))
	}
	if len(rawEvents) == 0 {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("ledger entry %s not found", id))
	}

	e := &aggregate.LedgerEntry{}
	for _, raw := range rawEvents {
		evt, err := unmarshalEvent(raw)
		if err != nil {
			return nil, fmt.Errorf("entry repository: unmarshal event %s: %w", raw.EventType, err)
		}
		e.Apply(evt)
		e.SetVersion(int64(raw.StreamRevision) + 1)
	}

	return e, nil
}

func unmarshalEvent(raw eventstore.RawEvent) (domain.Event, error) {
	switch raw.EventType {
	case "EntryPosted":
		var e aggregate.EntryPosted
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "EntrySettled":
		var e aggregate.EntrySettled_
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "EntryReversed":
		var e aggregate.EntryReversed_
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	default:
		return nil, fmt.Errorf("unknown event type: %s", raw.EventType)
	}
}

func isConflict(err error) bool {
	if err == nil {
		return false
	}
	esErr, _ := esdb.FromError(err)
	return esErr != nil && esErr.IsErrorCode(esdb.ErrorCodeWrongExpectedVersion)
}

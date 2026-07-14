package repository

import (
	"context"
	"encoding/json"
	"fmt"

	esdb "github.com/EventStore/EventStore-Client-Go/v4/esdb"
	"github.com/cbs/core/internal/accounts/aggregate"
	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/eventstore"
	"github.com/google/uuid"
)

// AccountRepository handles loading and saving Account aggregates.
// Write path: EventStoreDB (source of truth)
// Read path:  PostgreSQL (projection)
type AccountRepository struct {
	es *eventstore.Client
}

func NewAccountRepository(es *eventstore.Client) *AccountRepository {
	return &AccountRepository{es: es}
}

// Save persists all pending events from the Account aggregate to EventStoreDB.
// Uses optimistic concurrency: if the stream has moved since we loaded it, the write fails.
func (r *AccountRepository) Save(ctx context.Context, a *aggregate.Account) error {
	pending := a.PendingEvents()
	if len(pending) == 0 {
		return nil
	}

	streamName := eventstore.StreamName("account", a.ID())

	var expectedVersion esdb.ExpectedRevision
	if a.Version() == int64(len(pending)) {
		// New aggregate — stream must not exist.
		expectedVersion = esdb.NoStream{}
	} else {
		// Existing aggregate — expect the last written revision (0-indexed),
		// i.e. version before these pending events, minus one.
		expectedVersion = esdb.Revision(uint64(a.Version()) - uint64(len(pending)) - 1)
	}

	esEvents := make([]eventstore.EventData, 0, len(pending))
	for _, evt := range pending {
		esEvents = append(esEvents, eventstore.EventData{
			EventID:   uuid.New(),
			EventType: evt.EventType(),
			Data:      evt,
			Metadata: map[string]string{
				"aggregate_type": "account",
				"aggregate_id":   a.ID().String(),
			},
		})
	}

	if err := r.es.AppendToStream(ctx, streamName, expectedVersion, esEvents); err != nil {
		if isConflict(err) {
			return errors.New(errors.CodeOptimisticLock,
				fmt.Sprintf("account %s was modified concurrently — please retry", a.ID()))
		}
		return fmt.Errorf("account repository: append to stream: %w", err)
	}

	a.ClearPendingEvents()
	return nil
}

// GetByID loads an Account aggregate by replaying its event stream.
func (r *AccountRepository) GetByID(ctx context.Context, id uuid.UUID) (*aggregate.Account, error) {
	streamName := eventstore.StreamName("account", id)
	rawEvents, err := r.es.ReadStream(ctx, streamName)
	if err != nil {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("account %s not found", id))
	}
	if len(rawEvents) == 0 {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("account %s not found", id))
	}

	a := &aggregate.Account{}
	for _, raw := range rawEvents {
		evt, err := unmarshalEvent(raw)
		if err != nil {
			return nil, fmt.Errorf("account repository: unmarshal event %s: %w", raw.EventType, err)
		}
		a.Apply(evt)
		a.SetVersion(int64(raw.StreamRevision) + 1)
	}

	return a, nil
}

func unmarshalEvent(raw eventstore.RawEvent) (domain.Event, error) {
	switch raw.EventType {
	case "AccountOpened":
		var e aggregate.AccountOpened
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "AccountFrozen":
		var e aggregate.EvtAccountFrozen
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "AccountUnfrozen":
		var e aggregate.EvtAccountUnfrozen
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "AccountLimitsUpdated":
		var e aggregate.AccountLimitsUpdated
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

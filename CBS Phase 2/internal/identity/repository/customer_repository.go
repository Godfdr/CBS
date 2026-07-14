package repository

import (
	"context"
	"encoding/json"
	"fmt"

	esdb "github.com/EventStore/EventStore-Client-Go/v4/esdb"
	"github.com/cbs/core/internal/identity/aggregate"
	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/eventstore"
	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
)

// CustomerRepository handles loading and saving Customer aggregates.
// Write path: EventStoreDB (source of truth)
// Read path:  PostgreSQL (projection)
type CustomerRepository struct {
	es *eventstore.Client
	db *postgres.Pool
}

func NewCustomerRepository(es *eventstore.Client, db *postgres.Pool) *CustomerRepository {
	return &CustomerRepository{es: es, db: db}
}

// Save persists all pending events from the Customer aggregate to EventStoreDB.
// Uses optimistic concurrency: if the stream has moved since we loaded it, the write fails.
func (r *CustomerRepository) Save(ctx context.Context, c *aggregate.Customer) error {
	pending := c.PendingEvents()
	if len(pending) == 0 {
		return nil
	}

	streamName := eventstore.StreamName("customer", c.ID())

	// Determine expected version for optimistic concurrency
	var expectedVersion esdb.ExpectedRevision
	if c.Version() == int64(len(pending)) {
		// This is a new aggregate — stream must not exist
		expectedVersion = esdb.NoStream{}
	} else {
		// Existing aggregate — expect the last written revision (0-indexed),
		// i.e. version before these pending events, minus one.
		expectedVersion = esdb.Revision(uint64(c.Version()) - uint64(len(pending)) - 1)
	}

	// Build EventStoreDB event payloads
	esEvents := make([]eventstore.EventData, 0, len(pending))
	for _, evt := range pending {
		data, err := marshalEvent(evt)
		if err != nil {
			return fmt.Errorf("customer repository: marshal event: %w", err)
		}
		esEvents = append(esEvents, eventstore.EventData{
			EventID:   uuid.New(),
			EventType: evt.EventType(),
			Data:      data,
			Metadata: map[string]string{
				"aggregate_type": "customer",
				"aggregate_id":   c.ID().String(),
			},
		})
	}

	if err := r.es.AppendToStream(ctx, streamName, expectedVersion, esEvents); err != nil {
		// Optimistic concurrency conflict — another request modified this customer
		if isConflict(err) {
			return errors.New(errors.CodeOptimisticLock,
				fmt.Sprintf("customer %s was modified concurrently — please retry", c.ID()))
		}
		return fmt.Errorf("customer repository: append to stream: %w", err)
	}

	c.ClearPendingEvents()
	return nil
}

// GetByID loads a Customer aggregate by replaying its event stream.
func (r *CustomerRepository) GetByID(ctx context.Context, id uuid.UUID) (*aggregate.Customer, error) {
	streamName := eventstore.StreamName("customer", id)
	rawEvents, err := r.es.ReadStream(ctx, streamName)
	if err != nil {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("customer %s not found", id))
	}
	if len(rawEvents) == 0 {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("customer %s not found", id))
	}

	c := &aggregate.Customer{}
	for _, raw := range rawEvents {
		evt, err := unmarshalEvent(raw)
		if err != nil {
			return nil, fmt.Errorf("customer repository: unmarshal event %s: %w", raw.EventType, err)
		}
		c.Apply(evt)
		c.SetVersion(int64(raw.StreamRevision) + 1)
	}

	return c, nil
}

// ── Event serialisation ────────────────────────────────────────────────────

func marshalEvent(evt domain.Event) (any, error) {
	return evt, nil // structs are JSON-marshallable directly
}

func unmarshalEvent(raw eventstore.RawEvent) (domain.Event, error) {
	switch raw.EventType {
	case "CustomerCreated":
		var e aggregate.CustomerCreated
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "KYCStatusUpdated":
		var e aggregate.KYCStatusUpdated
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "CustomerFrozen": // EvtCustomerFrozen
		var e aggregate.EvtCustomerFrozen
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "CustomerUnfrozen":
		var e aggregate.EvtCustomerUnfrozen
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

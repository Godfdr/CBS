// Package repository handles persistence for the products bounded context.
package repository

import (
	"context"
	"encoding/json"
	"fmt"

	esdb "github.com/EventStore/EventStore-Client-Go/v4/esdb"
	"github.com/cbs/core/internal/products/aggregate"
	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/eventstore"
	"github.com/google/uuid"
)

// ProductRepository handles loading and saving Product aggregates.
// Write path: EventStoreDB (source of truth)
// Read path:  PostgreSQL (projection)
type ProductRepository struct {
	es *eventstore.Client
}

func NewProductRepository(es *eventstore.Client) *ProductRepository {
	return &ProductRepository{es: es}
}

// Save persists all pending events from the Product aggregate to EventStoreDB.
func (r *ProductRepository) Save(ctx context.Context, p *aggregate.Product) error {
	pending := p.PendingEvents()
	if len(pending) == 0 {
		return nil
	}

	streamName := eventstore.StreamName("product", p.ID())

	var expectedVersion esdb.ExpectedRevision
	if p.Version() == int64(len(pending)) {
		expectedVersion = esdb.NoStream{}
	} else {
		expectedVersion = esdb.Revision(uint64(p.Version()) - uint64(len(pending)) - 1)
	}

	esEvents := make([]eventstore.EventData, 0, len(pending))
	for _, evt := range pending {
		esEvents = append(esEvents, eventstore.EventData{
			EventID:   uuid.New(),
			EventType: evt.EventType(),
			Data:      evt,
			Metadata: map[string]string{
				"aggregate_type": "product",
				"aggregate_id":   p.ID().String(),
			},
		})
	}

	if err := r.es.AppendToStream(ctx, streamName, expectedVersion, esEvents); err != nil {
		if isConflict(err) {
			return errors.New(errors.CodeOptimisticLock,
				fmt.Sprintf("product %s was modified concurrently — please retry", p.ID()))
		}
		return fmt.Errorf("product repository: append to stream: %w", err)
	}

	p.ClearPendingEvents()
	return nil
}

// GetByID loads a Product aggregate by replaying its event stream.
func (r *ProductRepository) GetByID(ctx context.Context, id uuid.UUID) (*aggregate.Product, error) {
	streamName := eventstore.StreamName("product", id)
	rawEvents, err := r.es.ReadStream(ctx, streamName)
	if err != nil {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("product %s not found", id))
	}
	if len(rawEvents) == 0 {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("product %s not found", id))
	}

	p := &aggregate.Product{}
	for _, raw := range rawEvents {
		evt, err := unmarshalEvent(raw)
		if err != nil {
			return nil, fmt.Errorf("product repository: unmarshal event %s: %w", raw.EventType, err)
		}
		p.Apply(evt)
		p.SetVersion(int64(raw.StreamRevision) + 1)
	}

	return p, nil
}

func unmarshalEvent(raw eventstore.RawEvent) (domain.Event, error) {
	switch raw.EventType {
	case "ProductCreated":
		var e aggregate.ProductCreated
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "ProductActivated":
		var e aggregate.ProductActivated
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "ProductDeactivated":
		var e aggregate.ProductDeactivated
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "ProductDiscontinued":
		var e aggregate.EvtProductDiscontinued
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

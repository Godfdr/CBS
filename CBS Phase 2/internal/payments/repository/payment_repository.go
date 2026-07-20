package repository

import (
	"context"
	"encoding/json"
	"fmt"

	esdb "github.com/EventStore/EventStore-Client-Go/v4/esdb"
	"github.com/cbs/core/internal/payments/aggregate"
	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/pkg/eventstore"
	"github.com/google/uuid"
)

// PaymentRepository handles loading and saving Payment aggregates.
type PaymentRepository struct {
	es *eventstore.Client
}

func NewPaymentRepository(es *eventstore.Client) *PaymentRepository {
	return &PaymentRepository{es: es}
}

// Save persists all pending events from a Payment aggregate to EventStoreDB.
func (r *PaymentRepository) Save(ctx context.Context, p *aggregate.Payment) error {
	pending := p.PendingEvents()
	if len(pending) == 0 {
		return nil
	}

	streamName := eventstore.StreamName("payment", p.ID())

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
				"aggregate_type": "payment",
				"aggregate_id":   p.ID().String(),
			},
		})
	}

	if err := r.es.AppendToStream(ctx, streamName, expectedVersion, esEvents); err != nil {
		if isWrongVersion(err) {
			return errors.New(errors.CodeOptimisticLock,
				fmt.Sprintf("payment %s was modified concurrently", p.ID()))
		}
		return fmt.Errorf("payment repository: save: %w", err)
	}

	p.ClearPendingEvents()
	return nil
}

// GetByID loads a Payment aggregate by replaying its event stream.
func (r *PaymentRepository) GetByID(ctx context.Context, id uuid.UUID) (*aggregate.Payment, error) {
	streamName := eventstore.StreamName("payment", id)
	rawEvents, err := r.es.ReadStream(ctx, streamName)
	if err != nil || len(rawEvents) == 0 {
		return nil, errors.New(errors.CodeNotFound, fmt.Sprintf("payment %s not found", id))
	}

	p := &aggregate.Payment{}
	for _, raw := range rawEvents {
		evt, err := unmarshalEvent(raw)
		if err != nil {
			return nil, fmt.Errorf("payment repository: unmarshal %s: %w", raw.EventType, err)
		}
		p.Apply(evt)
		p.SetVersion(int64(raw.StreamRevision) + 1)
	}
	return p, nil
}

func unmarshalEvent(raw eventstore.RawEvent) (domain.Event, error) {
	switch raw.EventType {
	case "PaymentInstructed":
		var e aggregate.PaymentInstructed
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "PaymentProcessing":
		var e aggregate.PaymentProcessing
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "PaymentSettled":
		var e aggregate.PaymentSettled
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "PaymentFailed":
		var e aggregate.PaymentFailed
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "PaymentReturned":
		var e aggregate.PaymentReturned
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	default:
		return nil, fmt.Errorf("unknown event type: %s", raw.EventType)
	}
}

func isWrongVersion(err error) bool {
	if err == nil {
		return false
	}
	esErr, _ := esdb.FromError(err)
	return esErr != nil && esErr.IsErrorCode(esdb.ErrorCodeWrongExpectedVersion)
}

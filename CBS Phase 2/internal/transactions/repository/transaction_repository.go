package repository

import (
	"context"
	"encoding/json"
	"fmt"

	esdb "github.com/EventStore/EventStore-Client-Go/v4/esdb"
	"github.com/cbs/core/internal/shared/domain"
	"github.com/cbs/core/internal/shared/errors"
	"github.com/cbs/core/internal/transactions/aggregate"
	"github.com/cbs/core/pkg/eventstore"
	"github.com/google/uuid"
)

// TransactionRepository handles loading and saving Transaction aggregates.
type TransactionRepository struct {
	es *eventstore.Client
}

func NewTransactionRepository(es *eventstore.Client) *TransactionRepository {
	return &TransactionRepository{es: es}
}

// Save persists all pending events from a Transaction aggregate to EventStoreDB.
func (r *TransactionRepository) Save(ctx context.Context, t *aggregate.Transaction) error {
	pending := t.PendingEvents()
	if len(pending) == 0 {
		return nil
	}

	streamName := eventstore.StreamName("transaction", t.ID())

	var expectedVersion esdb.ExpectedRevision
	if t.Version() == int64(len(pending)) {
		expectedVersion = esdb.NoStream{}
	} else {
		expectedVersion = esdb.Revision(uint64(t.Version()) - uint64(len(pending)) - 1)
	}

	esEvents := make([]eventstore.EventData, 0, len(pending))
	for _, evt := range pending {
		esEvents = append(esEvents, eventstore.EventData{
			EventID:   uuid.New(),
			EventType: evt.EventType(),
			Data:      evt,
			Metadata: map[string]string{
				"aggregate_type": "transaction",
				"aggregate_id":   t.ID().String(),
			},
		})
	}

	if err := r.es.AppendToStream(ctx, streamName, expectedVersion, esEvents); err != nil {
		if isWrongVersion(err) {
			return errors.New(errors.CodeOptimisticLock,
				fmt.Sprintf("transaction %s was modified concurrently", t.ID()))
		}
		return fmt.Errorf("transaction repository: save: %w", err)
	}

	t.ClearPendingEvents()
	return nil
}

// GetByID loads a Transaction aggregate by replaying its event stream.
func (r *TransactionRepository) GetByID(ctx context.Context, id uuid.UUID) (*aggregate.Transaction, error) {
	streamName := eventstore.StreamName("transaction", id)
	rawEvents, err := r.es.ReadStream(ctx, streamName)
	if err != nil || len(rawEvents) == 0 {
		return nil, errors.New(errors.CodeNotFound,
			fmt.Sprintf("transaction %s not found", id))
	}

	t := &aggregate.Transaction{}
	for _, raw := range rawEvents {
		evt, err := unmarshalEvent(raw)
		if err != nil {
			return nil, fmt.Errorf("transaction repository: unmarshal %s: %w", raw.EventType, err)
		}
		t.Apply(evt)
		t.SetVersion(int64(raw.StreamRevision) + 1)
	}
	return t, nil
}

func unmarshalEvent(raw eventstore.RawEvent) (domain.Event, error) {
	switch raw.EventType {
	case "TransactionInitiated":
		var e aggregate.TransactionInitiated
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "TransactionProcessing":
		var e aggregate.TransactionProcessing
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "TransactionSettled":
		var e aggregate.TransactionSettled
		if err := json.Unmarshal(raw.Data, &e); err != nil {
			return nil, err
		}
		return e, nil
	case "TransactionFailed":
		var e aggregate.TransactionFailed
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

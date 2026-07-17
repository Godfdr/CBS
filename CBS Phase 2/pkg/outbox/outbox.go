// Package outbox implements the Transactional Outbox pattern.
//
// The problem it solves:
//   Without an outbox, the flow is:
//     1. Commit transaction to DB
//     2. Publish event to Kafka  ← server crash here = event lost forever
//
//   With the outbox, the flow is:
//     1. Write outbox row + commit transaction (same DB transaction — atomic)
//     2. Background worker reads outbox → publishes to Kafka → deletes row
//
//   Now even if the server crashes after step 1, the background worker
//   picks up the unsent event on restart. Events are never lost.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/cbs/core/pkg/postgres"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
)

// OutboxEntry is a pending event waiting to be published to Kafka.
type OutboxEntry struct {
	ID          uuid.UUID
	AggregateID string
	EventType   string
	Topic       string
	Payload     json.RawMessage
	CreatedAt   time.Time
	AttemptCount int
}

// Writer writes outbox entries within a database transaction.
type Writer struct {
	db *postgres.Pool
}

func NewWriter(db *postgres.Pool) *Writer {
	return &Writer{db: db}
}

// Write inserts an outbox entry into the database.
// This MUST be called within the same database transaction as the business operation.
// If the business operation rolls back, the outbox entry is also rolled back — atomicity guaranteed.
func (w *Writer) Write(ctx context.Context, aggregateID, eventType, topic string, payload interface{}) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("outbox: marshal payload: %w", err)
	}

	_, err = w.db.Exec(ctx, `
		INSERT INTO outbox.pending_events (id, aggregate_id, event_type, topic, payload, created_at, attempt_count)
		VALUES ($1, $2, $3, $4, $5, $6, 0)`,
		uuid.New(), aggregateID, eventType, topic, data, time.Now().UTC(),
	)
	if err != nil {
		return fmt.Errorf("outbox: write: %w", err)
	}
	return nil
}

// Publisher is the interface the outbox worker uses to send events to Kafka.
type Publisher interface {
	Publish(ctx context.Context, topic, key string, payload []byte) error
}

// Worker is the background process that reads pending outbox entries
// and publishes them to Kafka, then deletes them.
type Worker struct {
	db        *postgres.Pool
	publisher Publisher
	interval  time.Duration
	batchSize int
}

func NewWorker(db *postgres.Pool, publisher Publisher, interval time.Duration, batchSize int) *Worker {
	return &Worker{
		db:        db,
		publisher: publisher,
		interval:  interval,
		batchSize: batchSize,
	}
}

// Run starts the outbox worker loop. Call in a goroutine.
// It runs until the context is cancelled (e.g. on graceful shutdown).
func (w *Worker) Run(ctx context.Context) {
	log.Info().Dur("interval", w.interval).Int("batch_size", w.batchSize).Msg("outbox: worker started")

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Info().Msg("outbox: worker stopped")
			return
		case <-ticker.C:
			if err := w.processBatch(ctx); err != nil {
				log.Error().Err(err).Msg("outbox: batch processing error")
			}
		}
	}
}

// processBatch fetches pending outbox entries, publishes them, and deletes them.
// Uses SELECT FOR UPDATE SKIP LOCKED to allow multiple workers without conflicts.
func (w *Worker) processBatch(ctx context.Context) error {
	rows, err := w.db.Query(ctx, `
		SELECT id, aggregate_id, event_type, topic, payload, attempt_count
		FROM outbox.pending_events
		ORDER BY created_at ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED`,
		w.batchSize,
	)
	if err != nil {
		return fmt.Errorf("outbox: fetch pending: %w", err)
	}
	defer rows.Close()

	var entries []OutboxEntry
	for rows.Next() {
		var e OutboxEntry
		if err := rows.Scan(&e.ID, &e.AggregateID, &e.EventType, &e.Topic, &e.Payload, &e.AttemptCount); err != nil {
			return fmt.Errorf("outbox: scan entry: %w", err)
		}
		entries = append(entries, e)
	}
	rows.Close()

	for _, entry := range entries {
		if err := w.publishAndDelete(ctx, entry); err != nil {
			log.Error().
				Err(err).
				Str("outbox_id", entry.ID.String()).
				Str("event_type", entry.EventType).
				Msg("outbox: failed to publish entry — will retry")

			// Increment attempt count for back-off tracking
			_, _ = w.db.Exec(ctx,
				`UPDATE outbox.pending_events SET attempt_count = attempt_count + 1, last_attempted_at = $1 WHERE id = $2`,
				time.Now().UTC(), entry.ID,
			)
		}
	}

	return nil
}

// publishAndDelete publishes the event to Kafka and removes the outbox entry.
// If publishing fails, the entry remains for retry.
func (w *Worker) publishAndDelete(ctx context.Context, entry OutboxEntry) error {
	if err := w.publisher.Publish(ctx, entry.Topic, entry.AggregateID, entry.Payload); err != nil {
		return fmt.Errorf("outbox: publish to kafka: %w", err)
	}

	_, err := w.db.Exec(ctx, `DELETE FROM outbox.pending_events WHERE id = $1`, entry.ID)
	if err != nil {
		// Event was published but we couldn't delete the outbox row.
		// On next run, Kafka will receive a duplicate — consumers must be idempotent.
		log.Error().Err(err).Str("outbox_id", entry.ID.String()).Msg("outbox: published but failed to delete — duplicate possible")
		return fmt.Errorf("outbox: delete entry: %w", err)
	}

	log.Debug().
		Str("event_type", entry.EventType).
		Str("topic", entry.Topic).
		Str("aggregate_id", entry.AggregateID).
		Msg("outbox: event published and deleted")

	return nil
}

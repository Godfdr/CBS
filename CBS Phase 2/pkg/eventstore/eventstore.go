// Package eventstore provides the EventStoreDB client wrapper for the CBS.
// EventStoreDB is the source of truth — every domain event is written here first.
package eventstore

import (
	"context"
	"encoding/json"
	"fmt"

	esdb "github.com/EventStore/EventStore-Client-Go/v4/esdb"
	"github.com/google/uuid"
)

// Client wraps the EventStoreDB client with CBS-specific operations.
type Client struct {
	db *esdb.Client
}

// Config holds EventStoreDB connection configuration.
type Config struct {
	ConnectionString string // e.g. "esdb://localhost:2113?tls=false"
}

// Connect creates and validates a new EventStoreDB client.
func Connect(cfg Config) (*Client, error) {
	settings, err := esdb.ParseConnectionString(cfg.ConnectionString)
	if err != nil {
		return nil, fmt.Errorf("eventstore: parse connection string: %w", err)
	}

	db, err := esdb.NewClient(settings)
	if err != nil {
		return nil, fmt.Errorf("eventstore: create client: %w", err)
	}

	return &Client{db: db}, nil
}

// HealthCheck verifies EventStoreDB connectivity.
func (c *Client) HealthCheck(ctx context.Context) error {
	_, err := c.db.ReadStream(ctx, "$all", esdb.ReadStreamOptions{
		From:      esdb.Start{},
		Direction: esdb.Backwards,
	}, 1)
	if err != nil {
		return fmt.Errorf("eventstore: health check failed: %w", err)
	}
	return nil
}

// EventData wraps the raw data to append to a stream.
type EventData struct {
	EventID   uuid.UUID
	EventType string
	Data      any    // will be JSON-serialised
	Metadata  any    // optional metadata (e.g. causation ID, correlation ID)
}

// AppendToStream appends one or more events to a named stream.
// expectedVersion enforces optimistic concurrency:
//   - Pass esdb.Any{} to allow any version (no concurrency check)
//   - Pass esdb.NoStream{} to require the stream not exist yet
//   - Pass esdb.Revision(n) to require the stream is at version n
func (c *Client) AppendToStream(
	ctx context.Context,
	streamName string,
	expectedVersion esdb.ExpectedRevision,
	events []EventData,
) error {
	esdbEvents := make([]esdb.EventData, 0, len(events))
	for _, e := range events {
		data, err := json.Marshal(e.Data)
		if err != nil {
			return fmt.Errorf("eventstore: marshal event data for %s: %w", e.EventType, err)
		}

		var meta []byte
		if e.Metadata != nil {
			meta, err = json.Marshal(e.Metadata)
			if err != nil {
				return fmt.Errorf("eventstore: marshal event metadata for %s: %w", e.EventType, err)
			}
		}

		esdbEvents = append(esdbEvents, esdb.EventData{
			EventID:     e.EventID,
			EventType:   e.EventType,
			ContentType: esdb.ContentTypeJson,
			Data:        data,
			Metadata:    meta,
		})
	}

	_, err := c.db.AppendToStream(ctx, streamName, esdb.AppendToStreamOptions{
		ExpectedRevision: expectedVersion,
	}, esdbEvents...)
	if err != nil {
		return fmt.Errorf("eventstore: append to stream %s: %w", streamName, err)
	}
	return nil
}

// ReadStream reads all events from a stream from the beginning.
func (c *Client) ReadStream(ctx context.Context, streamName string) ([]RawEvent, error) {
	stream, err := c.db.ReadStream(ctx, streamName, esdb.ReadStreamOptions{
		From:      esdb.Start{},
		Direction: esdb.Forwards,
	}, ^uint64(0)) // max uint64 = read all
	if err != nil {
		return nil, fmt.Errorf("eventstore: read stream %s: %w", streamName, err)
	}
	defer stream.Close()

	var events []RawEvent
	for {
		evt, err := stream.Recv()
		if err != nil {
			break // EOF or error — both mean we're done
		}
		events = append(events, RawEvent{
			EventID:        evt.Event.EventID,
			EventType:      evt.Event.EventType,
			StreamID:       evt.Event.StreamID,
			StreamRevision: evt.Event.EventNumber,
			Data:           evt.Event.Data,
			Metadata:       evt.Event.UserMetadata,
		})
	}
	return events, nil
}

// RawEvent holds the raw bytes of an event read from EventStoreDB.
type RawEvent struct {
	EventID        uuid.UUID
	EventType      string
	StreamID       string
	StreamRevision uint64
	Data           []byte
	Metadata       []byte
}

// StreamName returns the canonical stream name for a given aggregate type and ID.
// Convention: "{aggregate-type}-{aggregate-id}"
// e.g. "customer-550e8400-e29b-41d4-a716-446655440000"
func StreamName(aggregateType string, id uuid.UUID) string {
	return fmt.Sprintf("%s-%s", aggregateType, id.String())
}

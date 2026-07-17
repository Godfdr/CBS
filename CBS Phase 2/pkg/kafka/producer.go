// Package kafka provides a Kafka producer for the CBS event bus.
package kafka

import (
	"context"
	"fmt"
	"time"

	"github.com/rs/zerolog/log"
	kafkago "github.com/segmentio/kafka-go"
)

// Config holds Kafka producer configuration.
type Config struct {
	Brokers []string
	// Optional per-topic writer overrides
}

// Producer wraps kafka-go with CBS-specific publishing behaviour.
type Producer struct {
	writers map[string]*kafkago.Writer // topic → writer
	brokers []string
}

// NewProducer creates a new Kafka producer.
func NewProducer(cfg Config) *Producer {
	return &Producer{
		writers: make(map[string]*kafkago.Writer),
		brokers: cfg.Brokers,
	}
}

// Publish sends a message to a Kafka topic.
// Implements outbox.Publisher.
func (p *Producer) Publish(ctx context.Context, topic, key string, payload []byte) error {
	w := p.writerFor(topic)

	msg := kafkago.Message{
		Key:   []byte(key),
		Value: payload,
		Time:  time.Now().UTC(),
		Headers: []kafkago.Header{
			{Key: "content-type", Value: []byte("application/json")},
			{Key: "source", Value: []byte("cbs-core")},
		},
	}

	if err := w.WriteMessages(ctx, msg); err != nil {
		return fmt.Errorf("kafka: publish to %s: %w", topic, err)
	}

	log.Debug().
		Str("topic", topic).
		Str("key", key).
		Int("payload_bytes", len(payload)).
		Msg("kafka: message published")

	return nil
}

// Close gracefully closes all topic writers.
func (p *Producer) Close() error {
	for topic, w := range p.writers {
		if err := w.Close(); err != nil {
			log.Error().Err(err).Str("topic", topic).Msg("kafka: error closing writer")
		}
	}
	return nil
}

// HealthCheck verifies Kafka connectivity by checking broker metadata.
func (p *Producer) HealthCheck(ctx context.Context) error {
	if len(p.brokers) == 0 {
		return fmt.Errorf("kafka: no brokers configured")
	}
	conn, err := kafkago.DialContext(ctx, "tcp", p.brokers[0])
	if err != nil {
		return fmt.Errorf("kafka: health check failed: %w", err)
	}
	conn.Close()
	return nil
}

func (p *Producer) writerFor(topic string) *kafkago.Writer {
	if w, ok := p.writers[topic]; ok {
		return w
	}
	w := &kafkago.Writer{
		Addr:         kafkago.TCP(p.brokers...),
		Topic:        topic,
		Balancer:     &kafkago.LeastBytes{},
		RequiredAcks: kafkago.RequireOne, // ack from leader only — balance speed vs durability
		Async:        false,              // synchronous writes — we need confirmation before deleting outbox row
		BatchTimeout: 10 * time.Millisecond,
		MaxAttempts:  3,
	}
	p.writers[topic] = w
	return w
}

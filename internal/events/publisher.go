package events

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/segmentio/kafka-go"
)

// Publisher publishes validated OrderEvents. Implementations must be safe
// for concurrent use. Producing must NEVER break HTTP: the outbox relay
// (RunRelay) retries; failed rows stay published_at IS NULL.
type Publisher interface {
	Publish(ctx context.Context, ev OrderEvent) error
	Close() error
}

// CatalogPublisher publishes validated CatalogEvents. Like Publisher, it
// must be safe for concurrent use; catalog-service calls it best-effort
// after commit (a missed event self-heals via the vibe boot backfill).
type CatalogPublisher interface {
	PublishCatalog(ctx context.Context, ev CatalogEvent) error
	Close() error
}

// KafkaPublisher is a kafka-go based Publisher.
type KafkaPublisher struct {
	w     *kafka.Writer
	topic string
}

// NewKafkaPublisher dials brokers lazily (kafka-go connects on first use)
// and auto-creates the topic on first publish.
func NewKafkaPublisher(brokers []string, topic string) *KafkaPublisher {
	return &KafkaPublisher{
		//nolint:exhaustruct_v5 // third-party client: only tuned fields are set, the rest intentionally keep kafka-go defaults.
		w: &kafka.Writer{
			Addr:                   kafka.TCP(brokers...),
			Topic:                  topic,
			Balancer:               &kafka.Hash{}, // FNV-1a over the key: same order_id → same partition, in order.
			AllowAutoTopicCreation: true,
			RequiredAcks:           kafka.RequireOne,
			Async:                  false,
		},
		topic: topic,
	}
}

// Publish validates, marshals and produces one message keyed by order_id
// (same order lands on the same partition, in order).
func (p *KafkaPublisher) Publish(ctx context.Context, ev OrderEvent) error {
	err := ev.Validate()
	if err != nil {
		return err
	}

	raw, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("events: marshal: %w", err)
	}
	//nolint:exhaustruct_v5 // third-party client: only keyed-by-order payload is set, the rest intentionally keep kafka-go defaults.
	msg := kafka.Message{
		Key:   []byte(ev.OrderID),
		Value: raw,
		Time:  time.Now().UTC(),
	}
	err = p.w.WriteMessages(ctx, msg)
	if err != nil {
		return fmt.Errorf("events: publish to %s: %w", p.topic, err)
	}

	return nil
}

// PublishCatalog validates, marshals and produces one message keyed by
// product_id (same product lands on the same partition, in order).
func (p *KafkaPublisher) PublishCatalog(ctx context.Context, ev CatalogEvent) error {
	err := ev.Validate()
	if err != nil {
		return err
	}

	raw, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("events: marshal: %w", err)
	}
	//nolint:exhaustruct_v5 // third-party client: only keyed-by-product payload is set, the rest intentionally keep kafka-go defaults.
	msg := kafka.Message{
		Key:   []byte(ev.ProductID),
		Value: raw,
		Time:  time.Now().UTC(),
	}
	err = p.w.WriteMessages(ctx, msg)
	if err != nil {
		return fmt.Errorf("events: publish to %s: %w", p.topic, err)
	}

	return nil
}

// Close flushes and releases the writer.
func (p *KafkaPublisher) Close() error { return p.w.Close() }

// NoopPublisher drops everything. Used when KAFKA_BROKERS is empty (dev
// memory mode) so the gateway boots without Kafka.
type NoopPublisher struct{}

func (NoopPublisher) Publish(_ context.Context, _ OrderEvent) error { return nil }
func (NoopPublisher) Close() error                                  { return nil }

// NoopCatalogPublisher drops everything. Used when KAFKA_BROKERS is empty.
type NoopCatalogPublisher struct{}

func (NoopCatalogPublisher) PublishCatalog(_ context.Context, _ CatalogEvent) error { return nil }
func (NoopCatalogPublisher) Close() error                                           { return nil }

// PublishBestEffort publishes and, on failure, logs and continues —
// a broker outage must never fail an HTTP request.
func PublishBestEffort(
	ctx context.Context,
	pub Publisher,
	ev OrderEvent,
	logf func(string, ...any),
) {
	err := pub.Publish(ctx, ev)
	if err != nil && logf != nil {
		logf("events: publish failed (continuing): %v", err)
	}
}

// PublishCatalogBestEffort publishes and, on failure, logs and continues —
// a broker outage must never fail an HTTP request.
func PublishCatalogBestEffort(
	ctx context.Context,
	pub CatalogPublisher,
	ev CatalogEvent,
	logf func(string, ...any),
) {
	if pub == nil {
		return
	}
	err := pub.PublishCatalog(ctx, ev)
	if err != nil && logf != nil {
		logf("events: catalog publish failed (continuing): %v", err)
	}
}

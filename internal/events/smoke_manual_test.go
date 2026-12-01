package events

// Temporary live-smoke helper (deleted after the smoke run, never committed).
// Publishes one OrderEvent through the real KafkaPublisher to the broker
// named by KAFKA_SMOKE_BROKERS (default localhost:9094).

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestManualSmoke(t *testing.T) {
	brokers := os.Getenv("KAFKA_SMOKE_BROKERS")
	if brokers == "" {
		brokers = "localhost:9094"
	}
	pub := NewKafkaPublisher([]string{brokers}, TopicOrders)
	defer pub.Close()
	ev := OrderEvent{
		Event:      EventOrderCreated,
		OrderID:    uuid.NewString(),
		OccurredAt: time.Now().UTC().Truncate(time.Millisecond),
		Data:       map[string]string{"smoke": "task-1"},
	}
	t.Logf("order_id=%s", ev.OrderID)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := pub.Publish(ctx, ev); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

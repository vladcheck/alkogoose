// Package events is the Kafka backbone for order lifecycle events.
//
// Single topic (TopicOrders), JSON payload:
//
//	{"event": "order.created|order.paid|order.cancelled",
//	 "order_id": "<uuid>", "occurred_at": "<rfc3339>"}
//
// plus an optional small string map ("data"). The gateway-audit consumer
// group (GroupGatewayAudit) archives every record into event_audit and
// commits the offset only after the insert is durable; redeliveries hit the
// (topic, partition, offset) unique key and collapse to a no-op.
package events

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// Sentinel errors for event validation failures.
var (
	ErrUnknownEvent = errors.New("events: unknown event")
	ErrZeroOccurred = errors.New("events: occurred_at is zero")
	ErrNoBrokers    = errors.New("events: no brokers")
)

// TopicOrders is the only topic this service uses.
const TopicOrders = "alkogoose.orders"

// GroupGatewayAudit is the consumer group that archives events.
const GroupGatewayAudit = "gateway-audit"

// Order lifecycle event names carried in OrderEvent.Event.
const (
	EventOrderCreated   = "order.created"
	EventOrderPaid      = "order.paid"
	EventOrderCancelled = "order.cancelled"
)

// OrderEvent is the JSON payload published to TopicOrders.
type OrderEvent struct {
	Event      string            `json:"event"`
	OrderID    string            `json:"order_id"`
	OccurredAt time.Time         `json:"occurred_at"`
	Data       map[string]string `json:"data,omitempty"`
}

// Validate rejects unknown event names, non-UUID order IDs and zero timestamps.
func (e OrderEvent) Validate() error {
	switch e.Event {
	case EventOrderCreated, EventOrderPaid, EventOrderCancelled:
	default:
		return fmt.Errorf("%w: %q", ErrUnknownEvent, e.Event)
	}
	_, err := uuid.Parse(e.OrderID)
	if err != nil {
		return fmt.Errorf("events: bad order_id %q: %w", e.OrderID, err)
	}
	if e.OccurredAt.IsZero() {
		return ErrZeroOccurred
	}

	return nil
}

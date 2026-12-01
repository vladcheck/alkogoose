package events

import "time"

// OutboxRecord is one unpublished order event waiting in the store.
// The relay (RunRelay) claims unpublished rows in ID order, publishes
// their payloads to Kafka and marks them published. Payload is the
// OrderEvent JSON; Data always carries v:"1".
type OutboxRecord struct {
	ID        int64
	OrderID   string
	Event     string
	Payload   []byte
	CreatedAt time.Time
}

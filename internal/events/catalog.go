package events

import (
	"errors"
	"fmt"
	"time"
)

// TopicCatalog carries product lifecycle events (ADR-0005): catalog-service
// publishes after commit, vibe-service (GroupVibeIndexer) re-indexes product
// vectors. Delivery is best-effort; a missed event self-heals via the vibe
// boot backfill (EnsureVibeIndexed), and dict-only scoring covers the gap.
//
// JSON payload:
//
//	{"event": "product.created|product.updated",
//	 "product_id": "<uuid>", "occurred_at": "<rfc3339>"}
const TopicCatalog = "alkogoose.catalog"

// GroupVibeIndexer is the consumer group that re-indexes product vectors.
const GroupVibeIndexer = "vibe-indexer"

// Product lifecycle event names carried in CatalogEvent.Event.
const (
	EventProductCreated = "product.created"
	EventProductUpdated = "product.updated"
)

// errEmptyProductID is returned for catalog events without a product.
var errEmptyProductID = errors.New("events: empty product_id")

// CatalogEvent is the JSON payload published to TopicCatalog.
type CatalogEvent struct {
	Event      string    `json:"event"`
	ProductID  string    `json:"product_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

// Validate rejects unknown event names, empty product IDs and zero timestamps.
func (e CatalogEvent) Validate() error {
	switch e.Event {
	case EventProductCreated, EventProductUpdated:
	default:
		return fmt.Errorf("%w: %q", ErrUnknownEvent, e.Event)
	}
	if e.ProductID == "" {
		return errEmptyProductID
	}
	if e.OccurredAt.IsZero() {
		return ErrZeroOccurred
	}

	return nil
}

-- +goose Up
-- 0006: transactional outbox for order lifecycle events.
--
-- Store mutations (create/pay/cancel/recreate) insert one row here in the
-- same transaction as the order change; the relay (internal/events/relay.go)
-- claims unpublished rows in id order, publishes them to Kafka and marks
-- them published. The event CHECK repeats 0005 (same 3 order lifecycle
-- events); payload is the events.OrderEvent JSON with data.v = "1".
CREATE TABLE event_outbox (
    id BIGSERIAL PRIMARY KEY,
    order_id UUID NOT NULL,
    event TEXT NOT NULL CHECK (event IN ('order.created', 'order.paid', 'order.cancelled')),
    payload JSONB NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_at TIMESTAMPTZ NULL
);

-- The relay poll: unpublished rows in insertion order.
CREATE INDEX event_outbox_unpublished_idx ON event_outbox (id) WHERE published_at IS NULL;

-- +goose Down
-- 0006 down: drops the outbox. Unpublished rows are lost; already published
-- events stay in Kafka/event_audit (relay + consumer offsets unaffected).
DROP INDEX IF EXISTS event_outbox_unpublished_idx;
DROP TABLE IF EXISTS event_outbox;

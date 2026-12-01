-- +goose Up
-- 0005: Kafka audit trail for order lifecycle events.
--
-- The gateway-audit consumer group archives every record from the
-- alkogoose.orders topic here and commits the Kafka offset only after the
-- insert is durable. The (topic, partition, "offset") unique key is the
-- idempotency key: a redelivered record hits ON CONFLICT DO NOTHING and
-- collapses to a no-op while the consumer still advances the offset.
-- "offset" is quoted: OFFSET is a reserved word in Postgres.
CREATE TABLE event_audit (
    id BIGSERIAL PRIMARY KEY,
    topic TEXT NOT NULL,
    partition INTEGER NOT NULL,
    "offset" BIGINT NOT NULL,
    event TEXT NOT NULL CHECK (event IN ('order.created', 'order.paid', 'order.cancelled')),
    order_id UUID NOT NULL,
    occurred_at TIMESTAMPTZ NOT NULL,
    data JSONB NOT NULL DEFAULT '{}',
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (topic, partition, "offset")
);

CREATE INDEX event_audit_order_idx ON event_audit (order_id, id);

-- +goose Down
-- 0005 down: drops the Kafka audit trail (consumer offsets in Kafka are
-- unaffected; the group will re-archive from its committed offsets).
DROP INDEX IF EXISTS event_audit_order_idx;
DROP TABLE IF EXISTS event_audit;

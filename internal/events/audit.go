package events

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// AuditKey is the consumer idempotency key: a redelivered
// (topic, partition, offset) must collapse to a no-op.
type AuditKey struct {
	Topic     string
	Partition int32
	Offset    int64
}

func (k AuditKey) String() string {
	return fmt.Sprintf("%s/%d/%d", k.Topic, k.Partition, k.Offset)
}

// AuditRecord is one consumed message ready for durable archiving.
type AuditRecord struct {
	Topic     string
	Partition int32
	Offset    int64
	Event     OrderEvent
}

// Key returns the idempotency key of the record.
func (r AuditRecord) Key() AuditKey {
	return AuditKey{Topic: r.Topic, Partition: r.Partition, Offset: r.Offset}
}

// AuditRepo durably archives consumed records. InsertAudit reports
// inserted=false (nil error) when the record was already archived.
type AuditRepo interface {
	InsertAudit(ctx context.Context, rec AuditRecord) (inserted bool, err error)
}

// PostgresAuditRepo stores records in event_audit.
// The (topic, partition, "offset") unique key makes the insert idempotent.
type PostgresAuditRepo struct {
	pool *pgxpool.Pool
}

// NewPostgresAuditRepo wraps an existing pgx pool (same one the store uses).
func NewPostgresAuditRepo(pool *pgxpool.Pool) *PostgresAuditRepo {
	return &PostgresAuditRepo{pool: pool}
}

// Pool exposes the underlying pool for wiring (consumer never needs it).
func (r *PostgresAuditRepo) Pool() *pgxpool.Pool { return r.pool }

// InsertAudit archives one record; duplicates of the idempotency key are a
// no-op returning inserted=false so the consumer still commits the offset.
func (r *PostgresAuditRepo) InsertAudit(ctx context.Context, rec AuditRecord) (bool, error) {
	if err := rec.Event.Validate(); err != nil {
		return false, err
	}
	data, err := json.Marshal(rec.Event.Data)
	if err != nil {
		return false, fmt.Errorf("events: marshal data: %w", err)
	}
	tag, err := r.pool.Exec(ctx, `
INSERT INTO event_audit (topic, partition, "offset", event, order_id, occurred_at, data)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (topic, partition, "offset") DO NOTHING`,
		rec.Topic, rec.Partition, rec.Offset,
		rec.Event.Event, rec.Event.OrderID, rec.Event.OccurredAt.UTC(), string(data),
	)
	if err != nil {
		return false, fmt.Errorf("events: audit insert: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

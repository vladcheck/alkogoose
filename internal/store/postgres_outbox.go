package store

import (
	"context"
	"fmt"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/vladcheck/alkogoose/internal/events"
)

// insertOutboxTx queues one event in the outbox inside the mutation's own
// transaction. Caller must commit/rollback.
func insertOutboxTx(ctx context.Context, tx pgx.Tx, orderID, event string, payload []byte) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO event_outbox (order_id, event, payload) VALUES ($1::uuid, $2, $3)`,
		uuidOrNil(orderID), event, string(payload))
	if err != nil {
		return fmt.Errorf("store: insert outbox: %w", err)
	}

	return nil
}

// insertPaidOutboxTx queues the order.paid event for a successful payment.
func insertPaidOutboxTx(ctx context.Context, tx pgx.Tx, orderID, paymentID, provider string,
	totalMinor int64,
) error {
	raw, err := outboxEventPayload(orderID, events.EventOrderPaid, map[string]string{
		"total_minor": strconv.FormatInt(totalMinor, 10),
		"payment_id":  paymentID,
		"provider":    provider,
	})
	if err != nil {
		return err
	}
	err = insertOutboxTx(ctx, tx, orderID, events.EventOrderPaid, raw)
	if err != nil {
		return err
	}

	return nil
}

// insertRecreatedOutboxTx queues the order.created event for a recreated order.
func insertRecreatedOutboxTx(ctx context.Context, tx pgx.Tx, nu Order, prevOrderID string) error {
	raw, err := outboxEventPayload(nu.ID, events.EventOrderCreated, map[string]string{
		"total_minor":   strconv.FormatInt(nu.TotalMinor, 10),
		"shop_id":       nu.ShopID,
		"slot":          nu.Slot,
		"prev_order_id": prevOrderID,
	})
	if err != nil {
		return err
	}
	err = insertOutboxTx(ctx, tx, nu.ID, events.EventOrderCreated, raw)
	if err != nil {
		return err
	}

	return nil
}

// ClaimOutboxBatch returns up to limit unpublished outbox rows in ID order.
func (p *Postgres) ClaimOutboxBatch(ctx context.Context, limit int) ([]events.OutboxRecord, error) {
	rows, err := p.pool.Query(ctx,
		`SELECT id, order_id::text, event, payload, created_at FROM event_outbox
		 WHERE published_at IS NULL ORDER BY id ASC LIMIT $1`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: claim outbox: %w", err)
	}
	defer rows.Close()
	var out []events.OutboxRecord
	for rows.Next() {
		var rec events.OutboxRecord
		err := rows.Scan(
			&rec.ID,
			&rec.OrderID,
			&rec.Event,
			&rec.Payload,
			&rec.CreatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("store: scan outbox: %w", err)
		}
		out = append(out, rec)
	}
	err = rows.Err()
	if err != nil {
		return nil, fmt.Errorf("store: claim outbox rows: %w", err)
	}

	return out, nil
}

// MarkOutboxPublished stamps published_at on the given outbox IDs.
// Empty ids is a no-op.
func (p *Postgres) MarkOutboxPublished(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	_, err := p.pool.Exec(ctx,
		`UPDATE event_outbox SET published_at=now() WHERE id = ANY($1)`, ids)
	if err != nil {
		return fmt.Errorf("store: mark outbox published: %w", err)
	}

	return nil
}

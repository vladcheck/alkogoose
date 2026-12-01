package events

import (
	"context"
	"encoding/json"
	"log"
	"math/rand/v2"
	"time"
)

// OutboxSource is the minimal store surface the relay needs: claim
// unpublished rows, mark them published. *store.Postgres and *store.Memory
// both satisfy it; no other store dependency is allowed here (ruling C2:
// events must not import store).
type OutboxSource interface {
	ClaimOutboxBatch(ctx context.Context, limit int) ([]OutboxRecord, error)
	MarkOutboxPublished(ctx context.Context, ids []int64) error
}

const (
	relayBatchSize   = 100
	relayBaseBackoff = 200 * time.Millisecond
	relayMaxBackoff  = 30 * time.Second
)

// RunRelay publishes outbox rows until ctx ends (nil error on cancellation).
// Per row: unmarshal to OrderEvent, Publish, collect the ID; malformed rows
// are logged and marked published so poison never loops; publish failures
// leave the row (and the rest of the batch) unmarked for the next round.
// Mark failures mean the next claim returns the same rows, so a row can be
// published twice (at-least-once; the audit key collapses the duplicate).
// Empty claims and store errors back off exponentially (base 200ms, cap 30s,
// ±20% jitter) instead of hot-spinning.
func RunRelay(ctx context.Context, src OutboxSource, pub Publisher, logger *log.Logger) error {
	logf := func(format string, args ...any) {
		if logger != nil {
			logger.Printf(format, args...)
		}
	}
	backoff := relayBaseBackoff
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		rows, err := src.ClaimOutboxBatch(ctx, relayBatchSize)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			logf("events: relay claim failed (will retry): %v", err)
			if !sleepOrDone(ctx, jitter(backoff)) {
				return nil
			}
			backoff = nextBackoff(backoff)
			continue
		}
		if len(rows) == 0 {
			if !sleepOrDone(ctx, jitter(backoff)) {
				return nil
			}
			backoff = nextBackoff(backoff)
			continue
		}
		var ids []int64
		failed := false
		for _, rec := range rows {
			var ev OrderEvent
			if err := json.Unmarshal(rec.Payload, &ev); err != nil || ev.Validate() != nil {
				logf("events: relay skipping malformed outbox row %d: unmarshal=%v validate=%v",
					rec.ID, err, ev.Validate())
				ids = append(ids, rec.ID)
				continue
			}
			if err := pub.Publish(ctx, ev); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				logf("events: relay publish failed (will retry) %d: %v", rec.ID, err)
				failed = true
				break
			}
			ids = append(ids, rec.ID)
		}
		if len(ids) > 0 {
			if err := src.MarkOutboxPublished(ctx, ids); err != nil {
				if ctx.Err() != nil {
					return nil
				}
				logf("events: relay mark failed (will republish) %v: %v", ids, err)
				failed = true
			}
		}
		// Back off on any failure (publish or mark) so a dead broker or
		// database is retried on a schedule, not hot-spun; reset on a
		// fully successful batch.
		if failed {
			if !sleepOrDone(ctx, jitter(backoff)) {
				return nil
			}
			backoff = nextBackoff(backoff)
			continue
		}
		backoff = relayBaseBackoff
	}
}

// sleepOrDone waits for d unless ctx ends first (false = ctx done).
func sleepOrDone(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// jitter spreads d by ±20%.
func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	delta := d / 5
	return d - delta + time.Duration(rand.Int64N(int64(delta)*2+1))
}

// nextBackoff doubles until the cap.
func nextBackoff(d time.Duration) time.Duration {
	if d >= relayMaxBackoff {
		return relayMaxBackoff
	}
	if d *= 2; d > relayMaxBackoff {
		return relayMaxBackoff
	}
	return d
}

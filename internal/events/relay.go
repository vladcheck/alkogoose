package events

import (
	"context"
	crand "crypto/rand"
	"encoding/json"
	"log/slog"
	"math/big"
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
// published twice (at-least-once; the duplicate lands as a second audit row, tolerated per spec).
// Empty claims and store errors back off exponentially (base 200ms, cap 30s,
// ±20% jitter) instead of hot-spinning.
// A nil logger discards the diagnostic lines.
func RunRelay(ctx context.Context, src OutboxSource, pub Publisher, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	backoff := relayBaseBackoff
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
		}
		next, stop := relayCycle(ctx, src, pub, logger, backoff)
		backoff = next
		if stop {
			return nil
		}
	}
}

// relayCycle runs one claim→publish→mark cycle, returning the backoff for
// the next cycle. stop=true means ctx ended: the caller must return.
func relayCycle(ctx context.Context, src OutboxSource, pub Publisher, logger *slog.Logger,
	backoff time.Duration,
) (time.Duration, bool) {
	rows, err := src.ClaimOutboxBatch(ctx, relayBatchSize)
	if err != nil {
		if ctx.Err() != nil {
			return backoff, true
		}
		logger.Warn("relay claim failed (will retry)", "error", err)
		recordRelayError(ctx)

		return relayWait(ctx, backoff)
	}
	if len(rows) == 0 {
		return relayWait(ctx, backoff)
	}
	ids, failed, stop := publishBatch(ctx, pub, logger, rows)
	if stop {
		return backoff, true
	}
	if len(ids) > 0 {
		merr := src.MarkOutboxPublished(ctx, ids)
		if merr != nil {
			if ctx.Err() != nil {
				return backoff, true
			}
			logger.Warn("relay mark failed (will republish)", "ids", ids, "error", merr)
			recordRelayError(ctx)
			failed = true
		}
	}
	if failed {
		return relayWait(ctx, backoff)
	}

	return relayBaseBackoff, false
}

// publishBatch publishes one claimed batch, returning the IDs to mark.
// failed=true means retry after a pause; stop=true means ctx ended.
// Malformed rows are marked (never retried): poison must not stall relay.
func publishBatch(ctx context.Context, pub Publisher, logger *slog.Logger,
	rows []OutboxRecord,
) ([]int64, bool, bool) {
	var ids []int64
	for _, rec := range rows {
		var ev OrderEvent
		err := json.Unmarshal(rec.Payload, &ev)
		if err != nil || ev.Validate() != nil {
			logger.Warn("relay skipping malformed outbox row",
				"row_id", rec.ID, "unmarshal_error", err, "validate_error", ev.Validate())
			ids = append(ids, rec.ID)

			continue
		}
		err = pub.Publish(ctx, ev)
		if err != nil {
			if ctx.Err() != nil {
				return ids, false, true
			}
			logger.Warn("relay publish failed (will retry)", "row_id", rec.ID, "error", err)
			recordRelayError(ctx)

			return ids, true, false
		}
		ids = append(ids, rec.ID)
	}

	return ids, false, false
}

// relayWait sleeps with jittered backoff, then returns the next backoff.
// stop=true means ctx ended: the caller must return.
func relayWait(ctx context.Context, backoff time.Duration) (time.Duration, bool) {
	if !sleepOrDone(ctx, jitter(backoff)) {
		return backoff, true
	}

	return nextBackoff(backoff), false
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

// jitter spreads d by ±20% using crypto randomness: backoff timing must
// not depend on a deterministic PRNG stream.
func jitter(d time.Duration) time.Duration {
	if d <= 0 {
		return 0
	}
	delta := d / 5
	n, err := crand.Int(crand.Reader, big.NewInt(int64(delta)*2+1))
	if err != nil {
		return d
	}

	return d - delta + time.Duration(n.Int64())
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

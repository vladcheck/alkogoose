package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/vladcheck/alkogoose/internal/events"
)

// RunCatalogConsumer consumes the catalog topic and re-indexes product
// vectors until ctx ends (ADR-0005: catalog → vibe). Offset commit happens
// only after a successful re-index (or a known-poison skip):
//   - malformed payload → log, commit (poison must not stall the partition);
//   - re-index error → no commit, redelivery retries (a TEI outage must not
//     silently skip products); brief pause so a down TEI is not hammered.
//
// ctx cancellation is a clean shutdown (nil error).
func RunCatalogConsumer(
	ctx context.Context, s *Server, brokers []string, topic, groupID string, logger *slog.Logger,
) error {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	r := events.NewKafkaReader(brokers, topic, groupID)
	defer func() {
		_ = r.Close()
	}()
	for {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}

			return fmt.Errorf("vibe: catalog fetch: %w", err)
		}
		var ev events.CatalogEvent
		err = json.Unmarshal(msg.Value, &ev)
		if err != nil || ev.Validate() != nil {
			logger.Warn("vibe catalog consumer skipping malformed message",
				"topic", msg.Topic, "partition", msg.Partition, "offset", msg.Offset)
			err = r.CommitMessages(ctx, msg)
			if err != nil {
				return fmt.Errorf("vibe: catalog commit poison: %w", err)
			}

			continue
		}
		err = s.refreshVibeEmbedding(ctx, ev.ProductID)
		if err != nil {
			logger.Warn("vibe catalog reindex failed (will retry)",
				"product_id", ev.ProductID, "error", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Second):
			}

			continue
		}
		err = r.CommitMessages(ctx, msg)
		if err != nil {
			return fmt.Errorf("vibe: catalog commit: %w", err)
		}
	}
}

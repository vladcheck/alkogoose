package events

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
)

// Message is one consumed record (subset of kafka.Message the loop needs).
type Message struct {
	Topic     string
	Partition int
	Offset    int64
	Value     []byte
}

// MessageReader fetches and commits messages. *kafka.Reader satisfies it via
// the adapter; tests use fakes.
type MessageReader interface {
	FetchMessage(ctx context.Context) (Message, error)
	CommitMessages(ctx context.Context, msgs ...Message) error
	Close() error
}

// KafkaReader adapts *kafka.Reader to MessageReader.
type KafkaReader struct {
	r *kafka.Reader
}

// NewKafkaReader joins GroupGatewayAudit from the last committed offset;
// a fresh group (no commits yet) reads from the beginning so backlog is
// never silently skipped.
func NewKafkaReader(brokers []string, topic, groupID string) *KafkaReader {
	//nolint:exhaustruct_v5 // third-party client: only tuned fields are set, the rest intentionally keep kafka-go defaults.
	return &KafkaReader{r: kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		Topic:          topic,
		GroupID:        groupID,
		MinBytes:       1,
		MaxBytes:       1 << 20, // 1 MiB
		CommitInterval: 0,       // manual commit only, after durable insert
		StartOffset:    kafka.FirstOffset,
		MaxWait:        500 * time.Millisecond,
	})}
}

// FetchMessage blocks until a message arrives or ctx ends.
func (k *KafkaReader) FetchMessage(ctx context.Context) (Message, error) {
	m, err := k.r.FetchMessage(ctx)
	if err != nil {
		return Message{}, err
	}

	return Message{Topic: m.Topic, Partition: m.Partition, Offset: m.Offset, Value: m.Value}, nil
}

// CommitMessages commits offsets.
func (k *KafkaReader) CommitMessages(ctx context.Context, msgs ...Message) error {
	kmsgs := make([]kafka.Message, len(msgs))
	for i, m := range msgs {
		//nolint:exhaustruct_v5 // third-party client: only routing fields are set, the rest intentionally keep kafka-go defaults.
		kmsgs[i] = kafka.Message{Topic: m.Topic, Partition: m.Partition, Offset: m.Offset}
	}

	return k.r.CommitMessages(ctx, kmsgs...)
}

// Close leaves the group.
func (k *KafkaReader) Close() error { return k.r.Close() }

// RunConsumer archives messages until ctx ends. Offset commit happens only
// after the audit insert is durable (or known duplicate):
//   - redelivery → insert reports inserted=false → still commit (progress);
//   - malformed payload → log, commit (poison must not stall the partition);
//   - insert error → no commit, redelivery retries the same record.
//
// ctx cancellation is a clean shutdown (nil error).
func RunConsumer(ctx context.Context, r MessageReader, repo AuditRepo, logger *slog.Logger) error {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	for {
		msg, err := r.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			recordConsumerError(ctx)

			return fmt.Errorf("events: fetch: %w", err)
		}
		var ev OrderEvent
		err = json.Unmarshal(msg.Value, &ev)
		if err != nil || ev.Validate() != nil {
			logger.Warn("consumer skipping malformed message",
				"topic", msg.Topic, "partition", msg.Partition, "offset", msg.Offset,
				"unmarshal_error", err, "validate_error", ev.Validate())
			err := r.CommitMessages(ctx, msg)
			if err != nil {
				recordConsumerError(ctx)

				return fmt.Errorf("events: commit poison: %w", err)
			}

			continue
		}
		_, err = repo.InsertAudit(ctx, AuditRecord{
			Topic:     msg.Topic,
			Partition: msg.Partition,
			Offset:    msg.Offset,
			Event:     ev,
		})
		if err != nil {
			// No commit: the next fetch redelivers and the unique key
			// keeps the retry idempotent. Brief pause so a down database
			// is not hammered; ctx cancellation still stops the loop.
			logger.Warn("consumer audit insert failed (will retry)",
				"topic", msg.Topic, "partition", msg.Partition, "offset", msg.Offset,
				"error", err)
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Second):
			}

			continue
		}
		err = r.CommitMessages(ctx, msg)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return nil
			}
			recordConsumerError(ctx)

			return fmt.Errorf("events: commit: %w", err)
		}
	}
}

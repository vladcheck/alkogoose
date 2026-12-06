package events

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"
)

// scriptReader replays a fixed script, then blocks until ctx ends.
type scriptReader struct {
	mu      sync.Mutex
	msgs    []Message
	commits [][]Message
}

func (r *scriptReader) FetchMessage(ctx context.Context) (Message, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.msgs) == 0 {
		<-ctx.Done()

		return Message{}, ctx.Err()
	}
	m := r.msgs[0]
	r.msgs = r.msgs[1:]

	return m, nil
}

func (r *scriptReader) CommitMessages(_ context.Context, msgs ...Message) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commits = append(r.commits, msgs)

	return nil
}

func (r *scriptReader) Close() error { return nil }

func mustValue(t *testing.T, ev OrderEvent) []byte {
	t.Helper()
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}

	return raw
}

// A redelivered message must be stored once but committed (progress must not
// stall); a poison message must be skipped and committed, never retried forever.
func TestConsumerInsertRedeliveredOnce(t *testing.T) {
	t.Parallel()
	ev := OrderEvent{
		Event:      EventOrderPaid,
		OrderID:    "123e4567-e89b-12d3-a456-426614174000",
		OccurredAt: time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
		Data:       nil,
	}
	raw := mustValue(t, ev)
	r := &scriptReader{mu: sync.Mutex{}, commits: nil, msgs: []Message{
		{Topic: TopicOrders, Partition: 0, Offset: 7, Value: raw},
		{Topic: TopicOrders, Partition: 0, Offset: 7, Value: raw}, // redelivery
		{Topic: TopicOrders, Partition: 0, Offset: 8, Value: []byte("{bogus")},
		{Topic: TopicOrders, Partition: 0, Offset: 9, Value: raw},
	}}
	repo := newMemoryAuditRepo()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	err := RunConsumer(
		ctx,
		r,
		repo,
		logger,
	)
	if err != nil && !errors.Is(err, context.DeadlineExceeded) &&
		!errors.Is(err, context.Canceled) {
		t.Fatalf("RunConsumer: %v", err)
	}
	if got := len(repo.seen); got != 2 {
		t.Fatalf("stored %d records, want 2 (offsets 7 and 9, poison 8 skipped)", got)
	}
	committed := 0
	for _, batch := range r.commits {
		committed += len(batch)
	}
	if committed != 4 {
		t.Fatalf("committed %d messages, want 4 (every fetched message commits)", committed)
	}
}

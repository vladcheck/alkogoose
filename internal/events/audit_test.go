package events

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// memoryAuditRepo mirrors the Postgres ON CONFLICT DO NOTHING semantics:
// second insert of the same (topic, partition, offset) reports inserted=false.
type memoryAuditRepo struct {
	mu   sync.Mutex
	seen map[AuditKey]OrderEvent
}

func newMemoryAuditRepo() *memoryAuditRepo {
	return &memoryAuditRepo{mu: sync.Mutex{}, seen: map[AuditKey]OrderEvent{}}
}

func (m *memoryAuditRepo) InsertAudit(_ context.Context, rec AuditRecord) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := rec.Key()
	if _, ok := m.seen[k]; ok {
		return false, nil
	}
	m.seen[k] = rec.Event

	return true, nil
}

func testRecord(partition int, offset int64) AuditRecord {
	return AuditRecord{
		Topic:     TopicOrders,
		Partition: partition,
		Offset:    offset,
		Event: OrderEvent{
			Event:      EventOrderCreated,
			OrderID:    "123e4567-e89b-12d3-a456-426614174000",
			OccurredAt: time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
			Data:       nil,
		},
	}
}

func TestIdempotencyKeyUniqueness(t *testing.T) {
	t.Parallel()
	repo := newMemoryAuditRepo()
	ctx := context.Background()
	rec := testRecord(0, 42)

	inserted, err := repo.InsertAudit(ctx, rec)
	if err != nil || !inserted {
		t.Fatalf("first insert: inserted=%v err=%v", inserted, err)
	}
	// Redelivery of the same (topic, partition, offset) must not duplicate.
	inserted, err = repo.InsertAudit(ctx, rec)
	if err != nil || inserted {
		t.Fatalf("redelivery: inserted=%v err=%v, want inserted=false", inserted, err)
	}
	// A different offset is a different record.
	rec2 := testRecord(0, 43)
	inserted, err = repo.InsertAudit(ctx, rec2)
	if err != nil || !inserted {
		t.Fatalf("next offset: inserted=%v err=%v", inserted, err)
	}
	// Same offset on a different partition is a different record.
	rec3 := testRecord(1, 42)
	inserted, err = repo.InsertAudit(ctx, rec3)
	if err != nil || !inserted {
		t.Fatalf("other partition: inserted=%v err=%v", inserted, err)
	}
	if got := len(repo.seen); got != 3 {
		t.Fatalf("stored %d records, want 3", got)
	}
}

func TestAuditKeyString(t *testing.T) {
	t.Parallel()
	k := AuditKey{Topic: TopicOrders, Partition: 0, Offset: 42}
	if k.String() == "" {
		t.Fatal("empty AuditKey string")
	}
	if (AuditKey{Topic: "", Partition: 0, Offset: 0}).String() == k.String() {
		t.Fatal("zero key collides with real key")
	}
}

// The durable guarantee lives in Postgres: the migration must enforce the
// (topic, partition, offset) unique key the consumer relies on.
func TestMigrationEnforcesIdempotencyKey(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", "0005_kafka_audit.sql"))
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(raw)
	for _, want := range []string{
		"event_audit",
		"UNIQUE",
		"topic",
		"partition",
		"offset",
		"+goose Up",
		"+goose Down",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("migration missing %q:\n%s", want, sql)
		}
	}
	// The unique constraint must cover exactly the idempotency triple on one
	// DDL line, e.g. UNIQUE (topic, partition, "offset").
	joined := strings.ToUpper(strings.Join(strings.Fields(sql), " "))
	if !strings.Contains(joined, "UNIQUE (TOPIC, PARTITION") ||
		!strings.Contains(joined, "OFFSET") {
		t.Fatalf("migration lacks UNIQUE(topic, partition, offset):\n%s", sql)
	}
}

package store_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The durable outbox lives in Postgres: the migration must create the
// event_outbox table with the payload + published_at columns, the 3-event
// CHECK (same as 0005) and the partial index the relay polls.
func TestMigrationCreatesOutbox(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("..", "..", "db", "migrations", "0006_event_outbox.sql"))
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	sql := string(raw)
	for _, want := range []string{
		"event_outbox",
		"published_at",
		"CHECK",
		"order.created",
		"order.paid",
		"order.cancelled",
		"+goose Up",
		"+goose Down",
		"WHERE published_at IS NULL",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("migration missing %q:\n%s", want, sql)
		}
	}
}

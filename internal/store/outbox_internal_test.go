package store

// Outbox claim/mark tests. Memory rows are seeded through the unexported
// appendOutbox helper (no exported test-only API); Postgres rows are seeded
// with direct SQL against a throwaway migrated database. No broker involved.

import (
	"context"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/events"
)

func seedOutboxRow(t *testing.T, m *Memory, event string) {
	t.Helper()
	m.appendOutbox(uuid.NewString(), event, []byte(`{"v":"1"}`))
}

func TestMemoryOutboxClaimMark(t *testing.T) {
	t.Parallel()
	m := NewMemory()
	ctx := context.Background()
	seedOutboxRow(t, m, events.EventOrderCreated)
	seedOutboxRow(t, m, events.EventOrderPaid)
	seedOutboxRow(t, m, events.EventOrderCancelled)

	rows, err := m.ClaimOutboxBatch(ctx, 2)
	if err != nil {
		t.Fatalf("claim: %v", err)
	}
	if len(rows) != 2 || rows[0].ID != 1 || rows[1].ID != 2 {
		t.Fatalf("first claim IDs = %v, want [1 2]", rows)
	}
	if rows[0].Event != events.EventOrderCreated || rows[1].Event != events.EventOrderPaid {
		t.Fatalf("events = %q %q", rows[0].Event, rows[1].Event)
	}

	err = m.MarkOutboxPublished(ctx, []int64{1, 2})
	if err != nil {
		t.Fatalf("mark: %v", err)
	}
	rows, err = m.ClaimOutboxBatch(ctx, 10)
	if err != nil || len(rows) != 1 || rows[0].ID != 3 {
		t.Fatalf("second claim = %v err=%v, want [ID 3]", rows, err)
	}
	err = m.MarkOutboxPublished(ctx, nil)
	if err != nil {
		t.Fatalf("mark empty: %v", err)
	}
}

func TestOutboxClaimOrdersById(t *testing.T) {
	t.Parallel()
	m := NewMemory()
	ctx := context.Background()
	for _, ev := range []string{events.EventOrderCreated, events.EventOrderPaid, events.EventOrderCancelled} {
		seedOutboxRow(t, m, ev)
	}
	var prev int64
	for i := range 3 {
		rows, err := m.ClaimOutboxBatch(ctx, 1)
		if err != nil || len(rows) != 1 {
			t.Fatalf("claim %d = %v err=%v", i, rows, err)
		}
		if rows[0].ID <= prev {
			t.Fatalf("IDs not strictly increasing: prev=%d got=%d", prev, rows[0].ID)
		}
		prev = rows[0].ID
		err = m.MarkOutboxPublished(ctx, []int64{rows[0].ID})
		if err != nil {
			t.Fatalf("mark: %v", err)
		}
	}
}

// newOutboxPostgres builds a throwaway migrated database for outbox tests.
// Skips gracefully when no DB is reachable (same as newTestPostgres).
func newOutboxPostgres(t *testing.T) *Postgres {
	t.Helper()
	ctx := context.Background()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://alkogoose@localhost:5433/alkogoose?sslmode=disable"
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Skipf("bad TEST_DATABASE_URL: %v", err)
	}
	dbName := "pgtest_outbox_" + time.Now().UTC().Format("20060102150405")
	adminCfg := cfg.Copy()
	adminCfg.ConnConfig.Database = "postgres"
	admin, err := pgxpool.NewWithConfig(ctx, adminCfg)
	if err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	defer admin.Close()
	err = admin.Ping(ctx)
	if err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	_, err = admin.Exec(ctx, `CREATE DATABASE "`+dbName+`"`)
	if err != nil {
		t.Skipf("cannot create throwaway db: %v", err)
	}
	err = db.MigrateUp(dsnForDB(t, dsn, dbName))
	if err != nil {
		t.Fatalf("migrate throwaway db: %v", err)
	}
	st, err := NewPostgres(ctx, dsnForDB(t, dsn, dbName))
	if err != nil {
		t.Fatalf("NewPostgres: %v", err)
	}
	t.Cleanup(func() {
		st.Close()
		admin2, err := pgxpool.NewWithConfig(ctx, adminCfg)
		if err != nil {
			return
		}
		defer admin2.Close()
		_, _ = admin2.Exec(ctx, `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
	})

	return st
}

func TestPostgresOutboxClaimMark(t *testing.T) {
	t.Parallel()
	st := newOutboxPostgres(t)
	ctx := context.Background()
	for _, ev := range []string{events.EventOrderCreated, events.EventOrderPaid} {
		_, err := st.pool.Exec(ctx,
			`INSERT INTO event_outbox (order_id, event, payload) VALUES ($1, $2, $3)`,
			uuid.NewString(), ev, `{"v":"1"}`)
		if err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	rows, err := st.ClaimOutboxBatch(ctx, 10)
	if err != nil || len(rows) != 2 {
		t.Fatalf("claim = %d rows err=%v, want 2", len(rows), err)
	}
	if rows[0].ID >= rows[1].ID {
		t.Fatalf("not ordered by id: %d %d", rows[0].ID, rows[1].ID)
	}
	err = st.MarkOutboxPublished(ctx, []int64{rows[0].ID, rows[1].ID})
	if err != nil {
		t.Fatalf("mark: %v", err)
	}
	rows, err = st.ClaimOutboxBatch(ctx, 10)
	if err != nil || len(rows) != 0 {
		t.Fatalf("after mark: %d rows err=%v, want 0", len(rows), err)
	}
}

func dsnForDB(t *testing.T, dsn, db string) string {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("bad dsn: %v", err)
	}
	u.Path = "/" + db

	return u.String()
}

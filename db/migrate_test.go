package db

// Goose migration seam: the embedded db/migrations/*.sql files must bring a
// blank database to the latest version, re-running must be a clean no-op,
// and down must roll everything back (then up again).

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// scratchDSN creates a throwaway database on the real postgres (compose db
// on :5433 or TEST_DATABASE_URL) and returns a DSN pointing at it. Skips
// when no DB is reachable, like the store parity suite.
func scratchDSN(t *testing.T) string {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://alkogoose@localhost:5433/alkogoose?sslmode=disable"
	}
	adb, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Skipf("bad TEST_DATABASE_URL: %v", err)
	}
	defer adb.Close()
	err = adb.PingContext(t.Context())
	if err != nil {
		t.Skipf("postgres unreachable: %v", err)
	}
	name := fmt.Sprintf("goose_%d_%d", os.Getpid(), time.Now().UnixNano())
	_, err = adb.ExecContext(t.Context(), fmt.Sprintf(`CREATE DATABASE "%s"`, name))
	if err != nil {
		t.Skipf("cannot create scratch db: %v", err)
	}
	t.Cleanup(func() {
		clean, err := sql.Open("pgx", dsn)
		if err != nil {
			return
		}
		defer clean.Close()
		clean.ExecContext(
			context.Background(),
			fmt.Sprintf(`DROP DATABASE IF EXISTS "%s" WITH (FORCE)`, name),
		)
	})
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse DSN: %v", err)
	}
	u.Path = "/" + name

	return u.String()
}

func appliedVersion(t *testing.T, dsn string) int64 {
	t.Helper()
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	var v int64
	err = conn.QueryRowContext(t.Context(), `SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied`).
		Scan(&v)
	if err != nil {
		t.Fatalf("goose_db_version unreadable: %v", err)
	}

	return v
}

func TestMigrateUpReachesLatestAndIsIdempotent(t *testing.T) {
	t.Parallel()
	dsn := scratchDSN(t)

	err := MigrateUp(dsn)
	if err != nil {
		t.Fatalf("MigrateUp on empty db: %v", err)
	}
	if v, want := appliedVersion(t, dsn), wantLatest(t); v != want {
		t.Fatalf("applied version = %d, want %d", v, want)
	}

	// 0004 artifacts must exist (the bug in #14: fresh migrate omitted them).
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	var shopCol int
	err = conn.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM information_schema.columns WHERE table_name='carts' AND column_name='shop_id'`).
		Scan(&shopCol)
	if err != nil ||
		shopCol != 1 {
		t.Fatalf("carts.shop_id missing (err=%v count=%d)", err, shopCol)
	}
	var checkDef string
	err = conn.QueryRowContext(t.Context(), `SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname='orders_status_check'`).
		Scan(&checkDef)
	if err != nil ||
		!strings.Contains(checkDef, "unpayable") {
		t.Fatalf("orders_status_check lacks unpayable: %q err=%v", checkDef, err)
	}
	var shops int
	err = conn.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM shops`).Scan(&shops)
	if err != nil || shops != 3 {
		t.Fatalf("shops rows = %d, want 3 (err=%v)", shops, err)
	}

	// Re-run on a migrated DB: clean no-op, still at the latest version.
	err = MigrateUp(dsn)
	if err != nil {
		t.Fatalf("MigrateUp rerun: %v", err)
	}
	if v, want := appliedVersion(t, dsn), wantLatest(t); v != want {
		t.Fatalf("applied version after rerun = %d, want %d", v, want)
	}
}

func TestMigrateDownToZeroThenUp(t *testing.T) {
	t.Parallel()
	dsn := scratchDSN(t)

	err := MigrateUp(dsn)
	if err != nil {
		t.Fatalf("MigrateUp: %v", err)
	}
	err = MigrateDown(dsn)
	if err != nil {
		t.Fatalf("MigrateDown: %v", err)
	}
	conn, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer conn.Close()
	var reg any
	// to_regclass returns NULL when the schema is fully rolled back.
	err = conn.QueryRowContext(t.Context(), `SELECT to_regclass('public.products')`).Scan(&reg)
	if err != nil {
		t.Fatalf("to_regclass: %v", err)
	}
	if reg != nil {
		t.Fatalf("products still present after MigrateDown")
	}

	// Down must not poison the version history: up again restores latest.
	err = MigrateUp(dsn)
	if err != nil {
		t.Fatalf("MigrateUp after down: %v", err)
	}
	if v, want := appliedVersion(t, dsn), wantLatest(t); v != want {
		t.Fatalf("applied version after down+up = %d, want %d", v, want)
	}
}

// wantLatest returns the latest embedded migration version: tests pin the
// live directory, not a hardcoded number, so adding 0005 needs no edits here.
func wantLatest(t *testing.T) int64 {
	t.Helper()
	v, err := LatestVersion()
	if err != nil {
		t.Fatalf("LatestVersion: %v", err)
	}

	return v
}

// A competing migration file with the same version (e.g. the 0004 pair
// carried by a sibling open PR) must fail loudly, never silently win by
// filesystem order. LatestVersion reports duplicates as errors.
func TestMigrationVersionsAreUnique(t *testing.T) {
	t.Parallel()
	_, err := LatestVersion()
	if err != nil {
		t.Fatalf("duplicate or unparseable migration version: %v", err)
	}
}

// Command migrate applies or rolls back the embedded goose migrations.
//
// Usage: go run ./cmd/migrate up|down|stamp [version]
//
// Connection: DATABASE_URL wins; when empty, the pgx driver falls back to
// the standard PG* environment (PGHOST, PGPORT, PGUSER, PGPASSWORD,
// PGDATABASE, PGSSLMODE). At least one source must be configured.
//
//   - up:    apply all pending migrations in order (no-op when current).
//   - down:  roll the schema back to zero (disaster recovery only).
//   - stamp [version]: record versions 1..version as applied without
//     running migration DDL (backfill for pre-goose databases that already
//     carry the schema); defaults to the latest embedded version.
//     Re-running is a no-op.
//
// Fail-hard with a non-zero exit on any error; safe for CI and deploy hooks.
package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/vladcheck/alkogoose/db"
)

func main() {
	err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, "migrate:", err)
		os.Exit(1)
	}
}

func dsnFromEnv() (string, error) {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn, nil
	}
	for _, k := range []string{"PGHOST", "PGPORT", "PGUSER", "PGPASSWORD", "PGDATABASE"} {
		if os.Getenv(k) != "" {
			// Empty DSN: the pgx driver picks up the PG* environment itself.
			return "", nil
		}
	}
	return "", fmt.Errorf(
		"DATABASE_URL is empty (or set PGHOST/PGPORT/PGUSER/PGPASSWORD/PGDATABASE)",
	)
}

func run() error {
	if len(os.Args) < 2 || len(os.Args) > 3 {
		return fmt.Errorf("usage: migrate up|down|stamp [version]")
	}
	dsn, err := dsnFromEnv()
	if err != nil {
		return err
	}
	switch os.Args[1] {
	case "up":
		if len(os.Args) != 2 {
			return fmt.Errorf("usage: migrate up")
		}

		return db.MigrateUp(dsn)
	case "down":
		if len(os.Args) != 2 {
			return fmt.Errorf("usage: migrate down")
		}

		return db.MigrateDown(dsn)
	case "stamp":
		var upTo int64
		if len(os.Args) == 3 {
			v, err := strconv.ParseInt(os.Args[2], 10, 64)
			if err != nil || v <= 0 {
				return fmt.Errorf("invalid version %q: want a positive integer", os.Args[2])
			}
			upTo = v
		}

		return db.Stamp(dsn, upTo)
	default:
		return fmt.Errorf("unknown command %q: want up|down|stamp", os.Args[1])
	}
}

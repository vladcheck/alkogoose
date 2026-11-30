// Command migrate applies or rolls back the embedded goose migrations.
//
// Usage: go run ./cmd/migrate up|down
//
// Connection: DATABASE_URL wins; when empty, the pgx driver falls back to
// the standard PG* environment (PGHOST, PGPORT, PGUSER, PGPASSWORD,
// PGDATABASE, PGSSLMODE). At least one source must be configured.
//
//   - up:   apply all pending migrations in order (no-op when current).
//   - down: roll the schema back to zero (disaster recovery only).
//
// Fail-hard with a non-zero exit on any error; safe for CI and deploy hooks.
package main

import (
	"fmt"
	"os"

	"github.com/vladcheck/alkogoose/db"
)

func main() {
	if err := run(); err != nil {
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
	return "", fmt.Errorf("DATABASE_URL is empty (or set PGHOST/PGPORT/PGUSER/PGPASSWORD/PGDATABASE)")
}

func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("usage: migrate up|down")
	}
	dsn, err := dsnFromEnv()
	if err != nil {
		return err
	}
	switch os.Args[1] {
	case "up":
		return db.MigrateUp(dsn)
	case "down":
		return db.MigrateDown(dsn)
	default:
		return fmt.Errorf("unknown command %q: want up|down", os.Args[1])
	}
}

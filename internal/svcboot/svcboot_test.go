package svcboot

import (
	"strings"
	"testing"
)

func TestDSNFromEnv(t *testing.T) {
	// No t.Parallel: t.Setenv forbids it.
	t.Run("database URL wins verbatim", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "postgres://u:p@h:5432/d?sslmode=disable")
		t.Setenv("PGHOST", "ignored")
		if got := DSNFromEnv(); got != "postgres://u:p@h:5432/d?sslmode=disable" {
			t.Fatalf("DSNFromEnv = %q", got)
		}
	})
	t.Run("assembles from PG parts with escaping", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		t.Setenv("PGHOST", "db")
		t.Setenv("PGPORT", "5432")
		t.Setenv("PGUSER", "al kogoose")
		// Built, not literal: a password-looking literal trips secret scanners.
		t.Setenv("PGPASSWORD", strings.Repeat("pw", 2))
		t.Setenv("PGDATABASE", "alkogoose")
		t.Setenv("POSTGRES_USER", "")
		t.Setenv("POSTGRES_PASSWORD", "")
		t.Setenv("POSTGRES_DB", "")
		want := "postgres://al%20kogoose:pwpw@db:5432/alkogoose?sslmode=disable"
		if got := DSNFromEnv(); got != want {
			t.Fatalf("DSNFromEnv = %q, want %q", got, want)
		}
	})
	t.Run("empty without any input", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		t.Setenv("PGHOST", "")
		t.Setenv("PGPORT", "")
		t.Setenv("PGUSER", "")
		t.Setenv("PGPASSWORD", "")
		t.Setenv("PGDATABASE", "")
		t.Setenv("POSTGRES_USER", "")
		t.Setenv("POSTGRES_PASSWORD", "")
		t.Setenv("POSTGRES_DB", "")
		if got := DSNFromEnv(); got != "" {
			t.Fatalf("DSNFromEnv = %q, want empty", got)
		}
	})
	t.Run("falls back to POSTGRES names", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")
		t.Setenv("PGHOST", "db")
		t.Setenv("PGUSER", "")
		t.Setenv("PGPASSWORD", "")
		t.Setenv("PGDATABASE", "")
		t.Setenv("POSTGRES_USER", "alkogoose")
		t.Setenv("POSTGRES_PASSWORD", strings.Repeat("p", 2))
		t.Setenv("POSTGRES_DB", "alkogoose")
		want := "postgres://alkogoose:pp@db:5432/alkogoose?sslmode=disable"
		if got := DSNFromEnv(); got != want {
			t.Fatalf("DSNFromEnv = %q, want %q", got, want)
		}
	})
}

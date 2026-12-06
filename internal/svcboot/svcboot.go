// Package svcboot holds the shared boot helpers for the service binaries
// (ADR-0005): store opening, JWT secret loading, Kafka coordinates and
// graceful HTTP serving. Migrations are NOT run here: in split mode the
// compose migrate one-shot owns the schema; only the embedded gateway
// auto-migrates (single process, no race).
package svcboot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/store"
)

// Seeder is the seed surface both backends provide.
type Seeder interface {
	store.Store
	SeedCatalog() int
	SeedUsers(adminHash, buyerHash string) int
	SeedShops() int
}

// Static boot errors (err113).
var (
	errEmptyJWTSecret = errors.New("JWT_SECRET is empty; set it or ALLOW_INSECURE_DEV=1 for dev")
	errSvcEmptyPort   = errors.New("svcboot: empty port")
	errSvcStopped     = errors.New("svcboot: server stopped unexpectedly")
)

// JWTSecret loads the signing secret, permitting the insecure dev default.
//
//nolint:gosec // dev-only fallback behind ALLOW_INSECURE_DEV, never in prod config.
func JWTSecret() (string, error) {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		if os.Getenv("ALLOW_INSECURE_DEV") != "1" {
			return "", errEmptyJWTSecret
		}
		jwtSecret = "dev-insecure-secret"
		slog.Warn("using insecure dev JWT secret", "reason", "ALLOW_INSECURE_DEV=1")
	}

	return jwtSecret, nil
}

// OpenAuditPool opens the consumer's own small pool (max 2 conns): it must
// not starve the store pool, and it closes independently on shutdown.
func OpenAuditPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 2
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	return pgxpool.NewWithConfig(dialCtx, cfg)
}

// DSNFromEnv returns the Postgres DSN: DATABASE_URL verbatim when set,
// otherwise assembled from the PG* environment (PGHOST/PGPORT/PGUSER/
// PGPASSWORD/PGDATABASE, with POSTGRES_USER/POSTGRES_PASSWORD/POSTGRES_DB
// as fallbacks for the compose .env names). Empty unless at least one
// input var is set, so memory mode stays the zero-config default. Compose
// passes the parts via env_file so no credential-bearing URL is
// interpolated in YAML (ADR-0005).
func DSNFromEnv() string {
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		return dsn
	}
	pgEnv := false
	for _, k := range []string{
		"PGHOST", "PGPORT", "PGUSER", "PGPASSWORD", "PGDATABASE",
		"POSTGRES_USER", "POSTGRES_PASSWORD", "POSTGRES_DB",
	} {
		if os.Getenv(k) != "" {
			pgEnv = true

			break
		}
	}
	if !pgEnv {
		return ""
	}
	u := &url.URL{ //nolint:exhaustruct_v5 // URL parts beyond scheme/user/host/path/query stay empty by design.
		Scheme: "postgres",
		User: url.UserPassword(
			envOr("PGUSER", envOr("POSTGRES_USER", "postgres")),
			envOr("PGPASSWORD", os.Getenv("POSTGRES_PASSWORD")),
		),
		Host:     net.JoinHostPort(envOr("PGHOST", "localhost"), envOr("PGPORT", "5432")),
		Path:     "/" + envOr("PGDATABASE", envOr("POSTGRES_DB", "postgres")),
		RawQuery: "sslmode=disable",
	}

	return u.String()
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}

	return def
}

// OpenStore connects Postgres when dsn is set, otherwise returns the memory
// backend. The caller owns the close func.
//
//nolint:ireturn // factory: callers depend on the Seeder contract, not the backend.
func OpenStore(ctx context.Context, dsn string, logger *slog.Logger) (Seeder, func(), error) {
	if dsn == "" {
		logger.Info("store ready", "mode", "memory")

		return store.NewMemory(), func() {}, nil
	}
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	pg, err := store.NewPostgres(dialCtx, dsn)
	cancel()
	if err != nil {
		return nil, nil, fmt.Errorf("postgres store: %w", err)
	}
	logger.Info("store ready", "mode", "postgres")

	return pg, pg.Close, nil
}

// KafkaConfig reads the backbone coordinates: brokers plus the orders and
// catalog topics and the audit consumer group (ADR-0005).
func KafkaConfig() ([]string, string, string, string) {
	brokers := SplitCSV(os.Getenv("KAFKA_BROKERS"))
	ordersTopic := os.Getenv("KAFKA_TOPIC")
	if ordersTopic == "" {
		ordersTopic = events.TopicOrders
	}
	catalogTopic := os.Getenv("KAFKA_CATALOG_TOPIC")
	if catalogTopic == "" {
		catalogTopic = events.TopicCatalog
	}
	groupID := os.Getenv("KAFKA_GROUP_ID")
	if groupID == "" {
		groupID = events.GroupGatewayAudit
	}

	return brokers, ordersTopic, catalogTopic, groupID
}

// SplitCSV parses a comma-separated env value, dropping empties.
func SplitCSV(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}

	return out
}

// Serve runs handler on port until ctx ends, then shuts down gracefully.
func Serve(ctx context.Context, handler http.Handler, port string, logger *slog.Logger) error {
	if port == "" {
		return errSvcEmptyPort
	}
	//nolint:exhaustruct_v5,gosec // only Addr+Handler tuned, no timeouts (as in main).
	httpSrv := &http.Server{Addr: ":" + port, Handler: handler}
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		logger.Info("listening", "addr", ":"+port)
		err := httpSrv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("listen failed", "addr", ":"+port, "error", err)
		}
	}()
	select {
	case <-ctx.Done():
	case <-stopped:
		return errSvcStopped
	}
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	return httpSrv.Shutdown(shutdownCtx)
}

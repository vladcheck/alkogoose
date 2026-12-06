package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/gateway"
	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

// newLogger builds the structured logger: single-line JSON on stdout for
// every gateway and events line (ADR-0004; Loki ships container stdout).
func newLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, nil))
}

func main() {
	logger := newLogger(os.Stdout)
	slog.SetDefault(logger)
	err := run()
	if err != nil {
		logger.Error("gateway exited", "error", err)
		os.Exit(1)
	}
}

// errEmptyJWTSecret is returned when no JWT secret is configured.
var errEmptyJWTSecret = errors.New("JWT_SECRET is empty; set it or ALLOW_INSECURE_DEV=1 for dev")

//nolint:gosec
func run() error {
	logger := slog.Default()
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		if os.Getenv("ALLOW_INSECURE_DEV") != "1" {
			return errEmptyJWTSecret
		}
		jwtSecret = "dev-insecure-secret"
		logger.Warn("using insecure dev JWT secret", "reason", "ALLOW_INSECURE_DEV=1")
	}
	webhookSecret := os.Getenv("WEBHOOK_SECRET")
	port := os.Getenv("PORT")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Telemetry (ADR-0004) is contractually optional: init failures and an
	// unreachable collector are logged and never stop serving. Shutdown
	// gets a bounded deadline so a dead endpoint cannot hang exit.
	otelShutdown := bootTelemetry(logger)
	defer shutdownTelemetry(logger, otelShutdown)

	dsn := os.Getenv("DATABASE_URL")
	var st seeder
	if dsn != "" {
		// Embedded goose migrations run before connect: a fresh volume
		// migrates itself, re-running on a current DB is a no-op.
		// Fail-hard: serving an unmigrated schema is worse than not serving.
		err := db.MigrateUp(dsn)
		if err != nil {
			return fmt.Errorf("postgres migrate (DATABASE_URL set): %w", err)
		}
		dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		pg, err := store.NewPostgres(dialCtx, dsn)
		cancel()
		if err != nil {
			return fmt.Errorf("postgres store (DATABASE_URL set): %w", err)
		}
		defer pg.Close()
		logger.Info("store ready", "mode", "postgres")
		st = pg
	} else {
		logger.Info("store ready", "mode", "memory")
		st = store.NewMemory()
	}
	seedStore(st)

	// Kafka backbone: publisher for order events, consumer archiving into
	// event_audit. No brokers = NoopPublisher (dev memory mode).
	// Consumer runs only on postgres (it needs the audit table) and only
	// when brokers are configured; producer failure never breaks HTTP
	// (RunRelay retries; failed rows stay published_at IS NULL).
	brokers, topic, groupID := kafkaEndpointConfig()
	pub := newEventPublisher(brokers, topic)
	defer func() {
		err := pub.Close()
		if err != nil {
			logger.Error("events publisher close failed", "error", err)
		}
	}()
	startEventBackbone(ctx, stop, st, pub, dsn, brokers, topic, groupID)

	return serveGateway(ctx, stop, st, jwtSecret, webhookSecret, port)
}

// serveGateway builds the HTTP handler and serves until ctx ends,
// shutting down gracefully on cancellation.
func serveGateway(ctx context.Context, stop context.CancelFunc, st seeder,
	jwtSecret, webhookSecret, port string,
) error {
	if port == "" {
		port = "8080"
	}
	srv := gateway.New(st, auth.NewManager(jwtSecret), webhookSecret)
	logger := slog.Default()
	if teiURL := os.Getenv("VIBE_TEI_URL"); teiURL != "" {
		srv.VibeEmbedder = vibe.NewTEI(teiURL)
		logger.Info("vibe vector search enabled", "tei_url", strings.ReplaceAll(teiURL, "\n", ""))
	} else {
		logger.Info("vibe vector search disabled", "reason", "VIBE_TEI_URL empty")
	}
	baseURL := os.Getenv("VIBE_LLM_BASE_URL")
	key := os.Getenv("VIBE_LLM_API_KEY")
	model := os.Getenv("VIBE_LLM_MODEL")
	if baseURL != "" && key != "" && model != "" {
		srv.VibePicker = vibe.NewChatPicker(baseURL, key, model)
		logger.Info("vibe: LLM picker enabled")
	}
	// Backfill vectors when the table is empty (fresh volume); runs in the
	// background so boot never waits for TEI, retries ~5 min, failures log.
	go func() {
		n, err := srv.EnsureVibeIndexed(ctx, 20, 15*time.Second)
		switch {
		case err != nil:
			logger.Warn("vibe: backfill failed (dict-only until reindex)", "error", err)
		case n > 0:
			logger.Info("vibe: backfilled product vectors", "count", n)
		}
	}()
	mux := http.NewServeMux()
	gateway.MountStatic(mux, gateway.StaticFS(), srv.Handler())
	addr := ":" + port
	//nolint:exhaustruct_v5,gosec // only Addr+Handler tuned, no timeouts (as in main).
	httpSrv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		logger.Info("gateway listening", "addr", addr)
		err := httpSrv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("gateway listen failed", "addr", addr, "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()

	return httpSrv.Shutdown(shutdownCtx)
}

// startEventBackbone runs the audit consumer (postgres only) and the outbox
// relay (every mode) until ctx ends. Consumer failure stops the gateway via
// stop; relay failures are retried inside RunRelay and never stop serving.
func startEventBackbone(
	ctx context.Context, stop context.CancelFunc, st seeder, pub events.Publisher,
	dsn string, brokers []string, topic, groupID string,
) {
	// Component attrs keep the relay/consumer distinction queryable in
	// Loki (replaces the "events-relay:"/"events-consumer:" log prefixes).
	consumerLog := slog.Default().With("component", "events-consumer")
	relayLog := slog.Default().With("component", "events-relay")
	go func() {
		err := runAuditConsumer(ctx, dsn, brokers, topic, groupID)
		if err != nil {
			consumerLog.Error("consumer stopped", "error", err)
			stop()
		} else {
			consumerLog.Info("consumer stopped")
		}
	}()
	go func() {
		err := events.RunRelay(ctx, st, pub, relayLog)
		if err != nil {
			relayLog.Error("relay stopped", "error", err)
			stop()
		} else {
			relayLog.Info("relay stopped")
		}
	}()
	relayLog.Info("relay started")
}

// runAuditConsumer archives order events into event_audit until ctx ends.
// It runs only on postgres with brokers configured; otherwise it logs and
// returns, leaving the outbox relay as the only background worker.
func runAuditConsumer(ctx context.Context, dsn string, brokers []string, topic, groupID string,
) error {
	logger := slog.Default().With("component", "events-consumer")
	if dsn == "" || len(brokers) == 0 {
		logger.Info("consumer disabled", "reason", "needs DATABASE_URL + KAFKA_BROKERS")

		return nil
	}
	// Create the topic before the group joins: joining while the topic
	// is missing can leave the consumer without an assignment until
	// restart. Soft failure: the broker/producer auto-create may cover it.
	err := events.EnsureTopic(ctx, brokers, topic, 1, 1)
	if err != nil {
		logger.Warn("ensure topic failed", "reason", "continuing; broker auto-create may cover it")
	} else {
		logger.Info("topic ready")
	}
	auditPool, err := openAuditPool(ctx, dsn)
	if err != nil {
		return fmt.Errorf("events audit pool: %w", err)
	}
	defer auditPool.Close()
	reader := events.NewKafkaReader(brokers, topic, groupID)
	defer func() {
		err := reader.Close()
		if err != nil {
			logger.Error("consumer close failed", "error", err)
		}
	}()
	logger.Info("consuming", "topic", topic, "group_id", groupID)

	return events.RunConsumer(ctx, reader, events.NewPostgresAuditRepo(auditPool), logger)
}

// bootTelemetry starts the opt-in OTel SDK (ADR-0004). It never fails:
// an init error only means telemetry stays off — a warn on the JSON log
// stream, serving continues regardless.
func bootTelemetry(logger *slog.Logger) func(context.Context) error {
	telemetryShutdown, initErr := gateway.InitOTel(context.Background(), otelConfig())
	if initErr != nil {
		logger.Warn("telemetry disabled (init failed)", "error", initErr)

		return func(context.Context) error { return nil }
	}

	return telemetryShutdown
}

// shutdownTelemetry flushes the OTel pipelines with a bounded deadline so
// a dead endpoint cannot hang exit (ADR-0004 graceful degradation).
func shutdownTelemetry(logger *slog.Logger, shutdown func(context.Context) error) {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	shutdownErr := shutdown(shutdownCtx)
	if shutdownErr != nil {
		logger.Warn("otel shutdown", "error", shutdownErr)
	}
}

// otelConfig reads the opt-in telemetry settings (ADR-0004): the OTLP/HTTP
// endpoint (empty = telemetry fully off) and the head-sampling ratio, with
// the 1.0 dev default kept when unset or malformed.
func otelConfig() gateway.OTelConfig {
	cfg := gateway.OTelConfig{
		Endpoint:       os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"),
		SampleRate:     1.0,
		ServiceName:    "spo-alkogoose-gateway",
		RuntimeMetrics: true,
	}
	if v := os.Getenv("OTEL_SAMPLE_RATE"); v != "" {
		f, ok := gateway.ParseSampleRate(v)
		if !ok {
			slog.Default().Warn("invalid OTEL_SAMPLE_RATE, using 1.0", "value", v)
		} else {
			cfg.SampleRate = f
		}
	}

	return cfg
}

// kafkaEndpointConfig reads the Kafka backbone coordinates from the
// environment, applying the compiled-in topic and group defaults.
func kafkaEndpointConfig() ([]string, string, string) {
	brokers := splitCSV(os.Getenv("KAFKA_BROKERS"))
	topic := os.Getenv("KAFKA_TOPIC")
	if topic == "" {
		topic = events.TopicOrders
	}
	groupID := os.Getenv("KAFKA_GROUP_ID")
	if groupID == "" {
		groupID = events.GroupGatewayAudit
	}

	return brokers, topic, groupID
}

// newEventPublisher builds the Kafka publisher, or a NoopPublisher when no
// brokers are configured (dev memory mode). The caller owns Close.
//
//nolint:ireturn // factory: callers depend on the Publisher contract, not the backend.
func newEventPublisher(brokers []string, topic string) events.Publisher {
	logger := slog.Default().With("component", "events-publisher")
	if len(brokers) == 0 {
		logger.Info("events publishing disabled", "reason", "KAFKA_BROKERS empty (noop)")

		return events.NoopPublisher{}
	}
	logger.Info("events publishing enabled", "topic", topic, "brokers", brokers)

	return events.NewKafkaPublisher(brokers, topic)
}

// splitCSV parses a comma-separated env value, dropping empties.
func splitCSV(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}

	return out
}

// openAuditPool is the consumer's own small pool (max 2 conns): it must not
// starve the store pool, and it closes independently on shutdown.
func openAuditPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.MaxConns = 2
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	return pgxpool.NewWithConfig(dialCtx, cfg)
}

// seeder is the seed surface both backends provide; the Store interface itself
// is unchanged, so internal/gateway needs no modifications.
type seeder interface {
	store.Store
	SeedCatalog() int
	SeedUsers(adminHash, buyerHash string) int
	SeedShops() int
}

func seedStore(st seeder) {
	const rub = "RUB"

	seedDemoProducts(st, rub)
	seedDemoUsers(st)
}

// seedDemoProducts loads the three demo products plus catalog and shops.
func seedDemoProducts(st seeder, rub string) {
	st.SeedProduct(store.Product{
		ID:           "",
		SKU:          "WINE-001",
		Name:         "Dry Red Wine",
		Description:  "A dry red wine for a cozy date",
		Kind:         "wine",
		Brand:        "Torres",
		AbvBp:        1300,
		AbvMode:      store.AbvModeExact,
		VolumeMl:     750,
		VintageYear:  2021,
		PriceMinor:   129900,
		Currency:     rub,
		NonAlcoholic: false,
		InStock:      true,
		Tags:         []string{"dry", "red", "date"},
		PhotoURLs:    []string{"/img/wine.jpg"},
		CreatedAt:    time.Time{},
	})
	st.SeedProduct(store.Product{
		ID:           "",
		SKU:          "BEER-001",
		Name:         "Craft Lager",
		Description:  "Crisp lager for a party with friends",
		Kind:         "beer",
		Brand:        "Baltika",
		AbvBp:        500,
		AbvMode:      store.AbvModeExact,
		VolumeMl:     500,
		VintageYear:  0,
		PriceMinor:   19900,
		NonAlcoholic: false,
		Currency:     rub,
		InStock:      true,
		Tags:         []string{"crisp", "lager", "party"},
		PhotoURLs:    []string{"/img/beer.jpg"},
		CreatedAt:    time.Time{},
	})
	st.SeedProduct(store.Product{
		ID:           "",
		SKU:          "SPIRIT-001",
		Name:         "Oak Whiskey",
		Description:  "Aged whiskey, a perfect gift",
		Kind:         "spirits",
		Brand:        "Macallan",
		AbvBp:        4000,
		AbvMode:      store.AbvModeExact,
		VolumeMl:     700,
		VintageYear:  2018,
		PriceMinor:   349900,
		Currency:     rub,
		NonAlcoholic: false,
		InStock:      true,
		Tags:         []string{"oak", "aged", "gift"},
		PhotoURLs:    []string{"/img/whiskey.jpg"},
		CreatedAt:    time.Time{},
	})
	st.SeedCatalog()
	st.SeedShops()
}

// seedDemoUsers creates the admin and buyer seed accounts unless disabled.
func seedDemoUsers(st seeder) {
	if os.Getenv("SEED_ADMIN") == "0" {
		return
	}
	adminPassword := seedPassword("SEED_ADMIN_PASSWORD")
	buyerPassword := seedPassword("SEED_BUYER_PASSWORD")
	if adminPassword == "" || buyerPassword == "" {
		slog.Warn("seed users skipped",
			"reason", "SEED_ADMIN_PASSWORD/SEED_BUYER_PASSWORD not set; "+
				"set them or SEED_ADMIN=0 to silence")

		return
	}
	hash, err := auth.HashPassword(adminPassword)
	if err != nil {
		return
	}
	st.SeedAdmin("admin@alkogoose.local", hash)
	buyerHash, err := auth.HashPassword(buyerPassword)
	if err != nil {
		return
	}
	st.SeedUsers(hash, buyerHash)
}

// seedPassword sources a dev seed credential from the environment. When unset,
// a dev session (ALLOW_INSECURE_DEV=1) gets a generated random password
// (logged as JSON); otherwise it returns "" so the caller skips user
// seeding instead of falling back to a committed secret.
func seedPassword(env string) string {
	if pw := os.Getenv(env); pw != "" {
		return pw
	}
	if os.Getenv("ALLOW_INSECURE_DEV") != "1" {
		return ""
	}
	var b [16]byte
	_, err := rand.Read(b[:])
	if err != nil {
		return ""
	}
	pw := hex.EncodeToString(b[:])
	slog.Warn("generated dev-only seed password",
		"env", env, "password", pw, "reason", "ALLOW_INSECURE_DEV=1")

	return pw
}

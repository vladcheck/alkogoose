package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/gateway"
	"github.com/vladcheck/alkogoose/internal/svcboot"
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

// errProxyMissingUpstreams wraps the proxy-mode missing-env error.
var errProxyMissingUpstreams = errors.New("proxy mode: missing upstream URLs")

func run() error {
	logger := slog.Default()
	if os.Getenv("IDENTITY_URL") != "" {
		return runProxyMode(logger)
	}
	jwtSecret, err := svcboot.JWTSecret()
	if err != nil {
		return err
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

	dsn := svcboot.DSNFromEnv()
	if dsn != "" {
		// Embedded goose migrations run before connect: a fresh volume
		// migrates itself, re-running on a current DB is a no-op.
		// Fail-hard: serving an unmigrated schema is worse than not serving.
		// (Split mode migrates via the compose migrate one-shot instead.)
		err := db.MigrateUp(dsn)
		if err != nil {
			return fmt.Errorf("postgres migrate (DATABASE_URL set): %w", err)
		}
	}
	st, closeStore, err := svcboot.OpenStore(ctx, dsn, logger)
	if err != nil {
		return err
	}
	defer closeStore()
	svcboot.SeedCatalogDomain(st)
	svcboot.SeedIdentityDomain(st)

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
func serveGateway(ctx context.Context, stop context.CancelFunc, st svcboot.Seeder,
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
	ctx context.Context, stop context.CancelFunc, st svcboot.Seeder, pub events.Publisher,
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
	auditPool, err := svcboot.OpenAuditPool(ctx, dsn)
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

// runProxyMode serves the SPA and proxies /v1/* to the service binaries
// (ADR-0005). Enabled by IDENTITY_URL; all four upstream URLs are required.
func runProxyMode(logger *slog.Logger) error {
	identity := os.Getenv("IDENTITY_URL")
	catalog := os.Getenv("CATALOG_URL")
	orders := os.Getenv("ORDERS_URL")
	vibeURL := os.Getenv("VIBE_URL")
	upstreams := map[string]string{
		"/v1/auth": identity, "/v1/me": identity,
		"/v1/users": identity, "/v1/admin/users": identity,
		"/v1/catalog": catalog, "/v1/shops": catalog,
		"/v1/uploads": catalog, "/v1/admin/products": catalog,
		"/v1/cart": orders, "/v1/orders": orders,
		"/v1/webhooks": orders, "/v1/admin/orders": orders,
		"/v1/vibe": vibeURL,
	}
	var missing []string
	for name, v := range map[string]string{
		"IDENTITY_URL": identity,
		"CATALOG_URL":  catalog,
		"ORDERS_URL":   orders,
		"VIBE_URL":     vibeURL,
	} {
		if v == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		slices.Sort(missing)

		return fmt.Errorf("%w: %s", errProxyMissingUpstreams, strings.Join(missing, ", "))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	otelShutdown := bootTelemetry(logger)
	defer shutdownTelemetry(logger, otelShutdown)
	// Empty secret: the proxy never signs or verifies; downstream services
	// verify JWT with the shared JWT_SECRET.
	srv := gateway.NewWithGroups(nil, auth.NewManager(""), "", 0)
	err := srv.MountProxy(upstreams)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	gateway.MountStatic(mux, gateway.StaticFS(), srv.Handler())
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	logger.Info("gateway proxy mode", "port", port)

	return svcboot.Serve(ctx, mux, port, logger)
}

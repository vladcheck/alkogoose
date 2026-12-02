package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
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

func main() {
	err := run()
	if err != nil {
		log.Fatal(err)
	}
}

// errEmptyJWTSecret is returned when no JWT secret is configured.
var errEmptyJWTSecret = errors.New("JWT_SECRET is empty; set it or ALLOW_INSECURE_DEV=1 for dev")

//nolint:gosec
func run() error {
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		if os.Getenv("ALLOW_INSECURE_DEV") != "1" {
			return errEmptyJWTSecret
		}
		jwtSecret = "dev-insecure-secret"
		fmt.Fprintln(os.Stderr, "WARNING: using insecure dev JWT secret (ALLOW_INSECURE_DEV=1)")
	}
	webhookSecret := os.Getenv("WEBHOOK_SECRET")
	port := os.Getenv("PORT")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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
		log.Print("store: postgres (DATABASE_URL set; migrations applied)")
		st = pg
	} else {
		log.Print("store: memory (DATABASE_URL empty)")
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
			log.Printf("events: publisher close: %v", err)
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
	if teiURL := os.Getenv("VIBE_TEI_URL"); teiURL != "" {
		srv.VibeEmbedder = vibe.NewTEI(teiURL)
		log.Printf("vibe: vector search enabled (TEI %q)", strings.ReplaceAll(teiURL, "\n", ""))
	} else {
		log.Print("vibe: dict-only mode (VIBE_TEI_URL empty)")
	}
	mux := http.NewServeMux()
	gateway.MountStatic(mux, gateway.StaticFS(), srv.Handler())
	addr := ":" + port
	//nolint:exhaustruct_v5,gosec // only Addr+Handler tuned, no timeouts (as in main).
	httpSrv := &http.Server{Addr: addr, Handler: mux}
	go func() {
		log.Printf("alkogoose gateway listening on %s", addr) //nolint:gosec // addr is :port.
		err := httpSrv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("gateway: listen: %v", err)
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
	go func() {
		err := runAuditConsumer(ctx, dsn, brokers, topic, groupID)
		if err != nil {
			log.Printf("events: consumer stopped: %v", err)
			stop()
		} else {
			log.Print("events: consumer stopped")
		}
	}()
	go func() {
		logger := log.New(os.Stderr, "events-relay: ", log.LstdFlags)
		err := events.RunRelay(ctx, st, pub, logger)
		if err != nil {
			log.Printf("events: relay stopped: %v", err)
			stop()
		} else {
			log.Print("events: relay stopped")
		}
	}()
	log.Print("events: relay started")
}

// runAuditConsumer archives order events into event_audit until ctx ends.
// It runs only on postgres with brokers configured; otherwise it logs and
// returns, leaving the outbox relay as the only background worker.
func runAuditConsumer(ctx context.Context, dsn string, brokers []string, topic, groupID string,
) error {
	if dsn == "" || len(brokers) == 0 {
		log.Print("events: consumer disabled (needs DATABASE_URL + KAFKA_BROKERS)")

		return nil
	}
	// Create the topic before the group joins: joining while the topic
	// is missing can leave the consumer without an assignment until
	// restart. Soft failure: the broker/producer auto-create may cover it.
	err := events.EnsureTopic(ctx, brokers, topic, 1, 1)
	if err != nil {
		log.Print("events: ensure topic failed (continuing; broker auto-create may cover it)")
	} else {
		log.Print("events: topic ready")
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
			log.Printf("events: consumer close: %v", err)
		}
	}()
	log.Printf("events: consuming %s as group %s", topic, groupID)

	return events.RunConsumer(ctx, reader, events.NewPostgresAuditRepo(auditPool),
		log.New(os.Stderr, "events-consumer: ", log.LstdFlags))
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
	if len(brokers) == 0 {
		log.Print("events: KAFKA_BROKERS empty, publishing disabled (noop)")

		return events.NoopPublisher{}
	}
	log.Printf("events: publishing to %s via %v", topic, brokers)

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
		ID:          "",
		SKU:         "WINE-001",
		Name:        "Dry Red Wine",
		Description: "A dry red wine for a cozy date",
		Kind:        "wine",
		Brand:       "Torres",
		AbvBp:       1300,
		VolumeMl:    750,
		VintageYear: 2021,
		PriceMinor:  129900,
		Currency:    rub,
		InStock:     true,
		Tags:        []string{"dry", "red", "date"},
		PhotoURLs:   []string{"/img/wine.jpg"},
		CreatedAt:   time.Time{},
	})
	st.SeedProduct(store.Product{
		ID:          "",
		SKU:         "BEER-001",
		Name:        "Craft Lager",
		Description: "Crisp lager for a party with friends",
		Kind:        "beer",
		Brand:       "Baltika",
		AbvBp:       500,
		VolumeMl:    500,
		VintageYear: 0,
		PriceMinor:  19900,
		Currency:    rub,
		InStock:     true,
		Tags:        []string{"crisp", "lager", "party"},
		PhotoURLs:   []string{"/img/beer.jpg"},
		CreatedAt:   time.Time{},
	})
	st.SeedProduct(store.Product{
		ID: "", SKU: "SPIRIT-001", Name: "Oak Whiskey", Description: "Aged whiskey, a perfect gift",
		Kind: "spirits", Brand: "Macallan", AbvBp: 4000, VolumeMl: 700, VintageYear: 2018,
		PriceMinor: 349900, Currency: rub, InStock: true, Tags: []string{"oak", "aged", "gift"},
		PhotoURLs: []string{"/img/whiskey.jpg"}, CreatedAt: time.Time{},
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
		fmt.Fprintln(
			os.Stderr,
			"WARNING: SEED_ADMIN_PASSWORD/SEED_BUYER_PASSWORD not set; "+
				"skipping seed user creation (set them or SEED_ADMIN=0 to silence)",
		)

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
// (logged to stderr); otherwise it returns "" so the caller skips user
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
	fmt.Fprintf(
		os.Stderr,
		"WARNING: %s not set; generated dev-only seed password (ALLOW_INSECURE_DEV=1): %s\n",
		env,
		pw,
	)

	return pw
}

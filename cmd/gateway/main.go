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
	"time"

	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/gateway"
	"github.com/vladcheck/alkogoose/internal/store"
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
	if port == "" {
		port = "8080"
	}

	var st seeder
	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		// Embedded goose migrations run before connect: a fresh volume
		// migrates itself, re-running on a current DB is a no-op.
		// Fail-hard: serving an unmigrated schema is worse than not serving.
		err := db.MigrateUp(dsn)
		if err != nil {
			return fmt.Errorf("postgres migrate (DATABASE_URL set): %w", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		pg, err := store.NewPostgres(ctx, dsn)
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

	srv := gateway.New(st, auth.NewManager(jwtSecret), webhookSecret)
	mux := http.NewServeMux()
	gateway.MountStatic(mux, gateway.StaticFS(), srv.Handler())
	addr := ":" + port
	log.Printf("alkogoose gateway listening on %s\n", addr)

	return http.ListenAndServe(addr, mux)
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
			"WARNING: SEED_ADMIN_PASSWORD/SEED_BUYER_PASSWORD not set; skipping seed user creation (set them or SEED_ADMIN=0 to silence)",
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

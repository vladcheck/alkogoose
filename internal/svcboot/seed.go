package svcboot

import (
	crand "crypto/rand"
	"encoding/hex"
	"log/slog"
	"os"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

// SeedCatalogDomain loads the demo products plus catalog and shops.
func SeedCatalogDomain(st Seeder) {
	const rub = "RUB"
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
		NonAlcoholic: false,
		Currency:     rub,
		InStock:      true,
		Tags:         []string{"oak", "aged", "gift"},
		PhotoURLs:    []string{"/img/whiskey.jpg"},
		CreatedAt:    time.Time{},
	})
	st.SeedCatalog()
	st.SeedShops()
}

// SeedIdentityDomain creates the admin and buyer seed accounts unless disabled.
func SeedIdentityDomain(st Seeder) {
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
	_, err := crand.Read(b[:])
	if err != nil {
		return ""
	}
	pw := hex.EncodeToString(b[:])
	slog.Warn("generated dev-only seed password",
		"env", env, "password", pw, "reason", "ALLOW_INSECURE_DEV=1")

	return pw
}

package events_test

// Memory-mode coverage lives in the external test package: internal
// package events must not import store (ruling C2), so the real Memory
// backend is driven from here through its public API.

import (
	"context"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestMemoryModeDrainsOutbox(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	st.SeedShops()
	pr := st.SeedProduct(
		store.Product{
			ID:          "",
			SKU:         "W-1",
			Name:        "Dry Red",
			Description: "",
			Kind:        "wine",
			Brand:       "",
			AbvBp:       0,
			VolumeMl:    0,
			VintageYear: 0,
			PriceMinor:  1000,
			Currency:    "RUB",
			Tags:        nil,
			PhotoURLs:   nil,
			InStock:     true,
			CreatedAt:   time.Time{},
		},
	)
	u, err := st.CreateUser("relay-mem@x.t", "hash", auth.BuyerRole)
	if err != nil {
		t.Fatal(err)
	}
	shops := st.ListShops()
	err = st.SetCartShop(u.ID, shops[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CreateOrderFromCart(u.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	err = events.RunRelay(ctx, st, events.NoopPublisher{}, nil)
	if err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	rows, err := st.ClaimOutboxBatch(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf(
			"outbox holds %d rows after NoopPublisher relay, want 0 (marked immediately)",
			len(rows),
		)
	}
}

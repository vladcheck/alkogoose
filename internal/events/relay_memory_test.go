package events_test

// Memory-mode coverage lives in the external test package: internal
// package events must not import store (ruling C2), so the real Memory
// backend is driven from here through its public API.

import (
	"context"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/events"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestMemoryModeDrainsOutbox(t *testing.T) {
	st := store.NewMemory()
	st.SeedShops()
	pr := st.SeedProduct(store.Product{SKU: "W-1", Name: "Dry Red", Kind: "wine", PriceMinor: 1000, Currency: "RUB", InStock: true})
	u, err := st.CreateUser("relay-mem@x.t", "hash", "buyer")
	if err != nil {
		t.Fatal(err)
	}
	shops := st.ListShops()
	if err := st.SetCartShop(u.ID, shops[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateOrderFromCart(u.ID, ""); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if err := events.RunRelay(ctx, st, events.NoopPublisher{}, nil); err != nil {
		t.Fatalf("RunRelay: %v", err)
	}
	rows, err := st.ClaimOutboxBatch(context.Background(), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 0 {
		t.Fatalf("outbox holds %d rows after NoopPublisher relay, want 0 (marked immediately)", len(rows))
	}
}

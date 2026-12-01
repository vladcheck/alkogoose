package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

// Ticket #11: SyncCart clamps over-qty to live stock and drops out-of-stock
// lines, reporting the before→after diff; with no shop it is a no-op.
func TestSyncCartPreview(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(
		store.Product{
			ID: "", SKU: "SYNC-1", Name: "Sync Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	shop := mustPickShop(t, s, "u")
	have := s.StockOf(p.ID, shop)

	if have < 2 {
		t.Fatalf("setup: stock = %d, want >= 2", have)
	}

	err := s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: have}})
	if err != nil {
		t.Fatal(err)
	}
	// Another buyer takes all but one unit.
	drainer := "sync-drain"
	err = s.SetCartShop(drainer, shop)
	if err != nil {
		t.Fatal(err)
	}
	err = s.ReplaceCart(
		drainer,
		[]store.CartLine{{ProductID: p.ID, Qty: have - 1}},
	)
	if err != nil {
		t.Fatal(err)
	}
	err = mustPay(t, s, drainer)
	if err != nil {
		t.Fatal(err)
	}
	before, after, changes := s.SyncCart("u")
	if len(before) != 1 || before[0].Qty != have {
		t.Fatalf("before = %+v, want qty %d", before, have)
	}
	if len(after) != 1 || after[0].Qty != 1 {
		t.Fatalf("after = %+v, want clamped qty 1", after)
	}
	if len(changes) != 1 || changes[0].ProductID != p.ID || changes[0].Before != have ||
		changes[0].After != 1 {
		t.Fatalf("changes = %+v", changes)
	}
	if cart := s.CartOf("u"); len(cart) != 1 || cart[0].Qty != 1 {
		t.Fatalf("sync must persist the clamp, cart = %+v", cart)
	}
	// Once the last unit goes, the line drops; checkout then refuses the
	// emptied cart.
	last := "sync-last"
	err = s.SetCartShop(last, shop)
	if err != nil {
		t.Fatal(err)
	}
	err = s.ReplaceCart(last, []store.CartLine{{ProductID: p.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	err = mustPay(t, s, last)
	if err != nil {
		t.Fatal(err)
	}
	before, after, changes = s.SyncCart("u")
	if len(before) != 1 || len(after) != 0 {
		t.Fatalf("before/after = %+v / %+v, want drop", before, after)
	}
	if len(changes) != 1 || changes[0].After != 0 {
		t.Fatalf("changes = %+v, want a drop marker", changes)
	}
	_, err = s.CreateOrderFromCart("u", "")
	if !errors.Is(err, store.ErrEmptyCart) {
		t.Fatalf("checkout of emptied cart = %v, want ErrEmptyCart", err)
	}
	// No picked shop: sync is a no-op.
	s2 := store.NewMemory()
	p2 := s2.SeedProduct(
		store.Product{
			ID: "", SKU: "SYNC-2", Name: "Shopless", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	err = s2.ReplaceCart("u", []store.CartLine{{ProductID: p2.ID, Qty: 3}})
	if err != nil {
		t.Fatal(err)
	}
	b, a, c := s2.SyncCart("u")
	if len(b) != 1 || len(a) != 1 || len(c) != 0 {
		t.Fatalf("shopless sync must be a no-op, got %+v / %+v / %+v", b, a, c)
	}
}

// mustPay creates and pays an order for the user's whole cart.
func mustPay(t *testing.T, s *store.Memory, userID string) error {
	t.Helper()
	o, err := s.CreateOrderFromCart(userID, "")
	if err != nil {
		return err
	}

	pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		return err
	}

	err = s.MarkPaymentSucceeded(pay.ID, "ext")
	if err != nil {
		return err
	}

	return nil
}

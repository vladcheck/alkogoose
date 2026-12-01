package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

// Finding 1: payment clears the cart lines but keeps the picked shop, so the
// next order starts at the same shop. Memory and Postgres must agree (the
// gateway only runs Memory, so the Postgres twin lives in postgres_test.go).
func TestNotePaymentSucceededKeepsShopPick(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(
		store.Product{
			ID: "", SKU: "PAY-SHOP-1", Name: "Pay Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	shop := mustPickShop(t, s, "payshop-u")
	if err := s.ReplaceCart("payshop-u", []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	o, err := s.CreateOrderFromCart("payshop-u", "")
	if err != nil {
		t.Fatal(err)
	}
	pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkPaymentSucceeded(pay.ID, "ext"); err != nil {
		t.Fatal(err)
	}
	s.NotePaymentSucceeded(o.ID)
	if got := s.CartOf("payshop-u"); len(got) != 0 {
		t.Fatalf("cart = %+v, want cleared after payment", got)
	}
	if got := s.CartShopOf("payshop-u"); got != shop {
		t.Fatalf("cart shop = %q, want picked shop %q kept after payment", got, shop)
	}
}

// Finding 2: pickup windows are per-shop capacity — the same slot at another
// shop must not conflict, while the same shop still blocks it.
func TestSlotBusyScopedByShop(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(
		store.Product{
			ID: "", SKU: "SLOT-SHOP-1", Name: "Slot Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	s.SeedShops()
	shops := s.ListShops()
	if len(shops) < 2 {
		t.Fatalf("shops = %d, want >= 2", len(shops))
	}
	slot := "10:00–12:00"
	for i, u := range []string{"slots-a", "slots-b"} {
		if err := s.SetCartShop(u, shops[i].ID); err != nil {
			t.Fatal(err)
		}
		if err := s.ReplaceCart(u, []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.CreateOrderFromCart("slots-a", slot); err != nil {
		t.Fatalf("first create: %v", err)
	}
	if _, err := s.CreateOrderFromCart("slots-b", slot); err != nil {
		t.Fatalf("same slot at another shop must not be busy, got %v", err)
	}
	if err := s.ReplaceCart("slots-a", []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateOrderFromCart("slots-a", slot); !errors.Is(err, store.ErrSlotBusy) {
		t.Fatalf("second create at the same shop = %v, want ErrSlotBusy", err)
	}
}

// Finding 3: recreating after switching the cart to another shop is rejected
// with ErrShopConflict (naming both shops) instead of silently mixing shops;
// re-picking the order's shop unblocks the recreate.
func TestRecreateOrderCrossShopConflict(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(
		store.Product{
			ID: "", SKU: "REC-SHOP-1", Name: "Race Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	s.SeedShops()
	shops := s.ListShops()
	shopA, shopB := shops[0].ID, shops[1].ID
	have := s.StockOf(p.ID, shopA)
	drainer := "recshop-drain"
	if err := s.SetCartShop(drainer, shopA); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart(
		drainer,
		[]store.CartLine{{ProductID: p.ID, Qty: have - 1}},
	); err != nil {
		t.Fatal(err)
	}
	if err := mustPay(t, s, drainer); err != nil {
		t.Fatal(err)
	}
	loser := "recshop-loser"
	if err := s.SetCartShop(loser, shopA); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart(loser, []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	o, err := s.CreateOrderFromCart(loser, "")
	if err != nil {
		t.Fatal(err)
	}
	winner := "recshop-winner"
	if err := s.SetCartShop(winner, shopA); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart(winner, []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := mustPay(t, s, winner); err != nil {
		t.Fatal(err)
	}
	pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	var lerr *store.InsufficientStockError
	if err := s.MarkPaymentSucceeded(pay.ID, "ext"); !errors.As(err, &lerr) {
		t.Fatalf("lost race = %v, want *InsufficientStockError", err)
	}
	// Switch the cart to another shop, then recreate.
	if err := s.SetCartShop(loser, shopB); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart(loser, []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecreateOrder(loser, o.ID, ""); !errors.Is(err, store.ErrShopConflict) {
		t.Fatalf("recreate across shops = %v, want ErrShopConflict", err)
	}
	if got, _ := s.OrderByID(o.ID); got.Status != "unpayable" {
		t.Fatalf("conflicted order status = %q, want it to stay unpayable", got.Status)
	}
	// Re-pick the order's shop and the recreate goes through (on a line
	// that still has stock at shop A).
	p2 := s.SeedProduct(
		store.Product{
			ID: "", SKU: "REC-SHOP-2", Name: "Spare Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	if err := s.SetCartShop(loser, shopA); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart(loser, []store.CartLine{{ProductID: p2.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecreateOrder(loser, o.ID, ""); err != nil {
		t.Fatalf("recreate at the order's shop: %v", err)
	}
}

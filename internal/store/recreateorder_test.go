package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

// Ticket #12: one action rebuilding a fresh order from the current cart
// minus dead lines; the conflicted order stays unpayable, no charge for
// the failed attempt.
func TestRecreateOrderAfterLostRace(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p1 := s.SeedProduct(
		store.Product{
			ID: "", SKU: "REC-1", Name: "Kept Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	p2 := s.SeedProduct(
		store.Product{
			ID: "", SKU: "REC-2", Name: "Dead Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 200,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	shop := mustPickShop(t, s, "u")
	// Leave exactly one unit of p2 so the order fits, then a winner drains it.
	have2 := s.StockOf(p2.ID, shop)
	drainer := "rec-drain"
	if err := s.SetCartShop(drainer, shop); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart(
		drainer,
		[]store.CartLine{{ProductID: p2.ID, Qty: have2 - 1}},
	); err != nil {
		t.Fatal(err)
	}
	if err := mustPay(t, s, drainer); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart("u", []store.CartLine{
		{ProductID: p1.ID, Qty: 1},
		{ProductID: p2.ID, Qty: 1},
	}); err != nil {
		t.Fatal(err)
	}
	o, err := s.CreateOrderFromCart("u", "12:00–14:00")
	if err != nil {
		t.Fatal(err)
	}
	// Winner takes the last p2 unit; u loses the race at payment.
	winner := "rec-winner"
	if err := s.SetCartShop(winner, shop); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceCart(winner, []store.CartLine{{ProductID: p2.ID, Qty: 1}}); err != nil {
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
	if len(lerr.Items) != 1 || lerr.Items[0].ProductID != p2.ID || lerr.Items[0].Name != p2.Name {
		t.Fatalf("dead lines = %+v, want p2 named", lerr.Items)
	}
	if got, _ := s.OrderByID(o.ID); got.Status != "unpayable" {
		t.Fatalf("loser status = %q, want unpayable", got.Status)
	}
	if _, err := s.CreatePayment(
		o.ID,
		o.TotalMinor,
		o.Currency,
		"stub",
	); !errors.Is(
		err,
		store.ErrUnpayable,
	) {
		t.Fatalf("retry payment = %v, want ErrUnpayable", err)
	}
	// One-tap recreate: fresh order minus the dead line, same slot kept.
	nu, err := s.RecreateOrder("u", o.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if nu.ID == o.ID || nu.Status != "created" {
		t.Fatalf("recreated order = %+v", nu)
	}
	if len(nu.Items) != 1 || nu.Items[0].ProductID != p1.ID {
		t.Fatalf("recreated items = %+v, want only p1", nu.Items)
	}
	if nu.Slot != "12:00–14:00" || nu.ShopID != shop {
		t.Fatalf("recreated order = %+v, want slot kept at picked shop", nu)
	}
	if got, _ := s.OrderByID(o.ID); got.Status != "unpayable" {
		t.Fatalf("conflicted order status = %q, want it to stay unpayable", got.Status)
	}
	if got, _ := s.PaymentByID(pay.ID); got.Status != "pending" {
		t.Fatalf("failed attempt payment = %q, want pending (no charge)", got.Status)
	}
	// The fresh order pays cleanly.
	npay, err := s.CreatePayment(nu.ID, nu.TotalMinor, nu.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkPaymentSucceeded(npay.ID, "ext"); err != nil {
		t.Fatal(err)
	}
	// Only unpayable orders recreate; strangers get not-found.
	if _, err := s.RecreateOrder("u", nu.ID, ""); !errors.Is(err, store.ErrConflict) {
		t.Fatalf("recreate of paid order = %v, want ErrConflict", err)
	}
	if _, err := s.RecreateOrder("stranger", o.ID, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("stranger recreate = %v, want ErrNotFound", err)
	}
}

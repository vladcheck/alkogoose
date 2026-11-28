package store_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

// pgSeedShopFixtures seeds shops + one product and returns a buyer with a
// sized cart. Test DBs already carry the 3 shops from migration 0003, so
// SeedShops backfills idempotently here.
func pgSeedShopFixtures(t *testing.T, st *store.Postgres, email, sku string, qty int) (store.Product, string) {
	t.Helper()
	st.SeedShops()
	if shops := st.ListShops(); len(shops) != 3 {
		t.Fatalf("ListShops = %d, want 3", len(shops))
	}
	pr, err := st.CreateProduct(store.Product{
		SKU: sku, Name: "Prod " + sku, Kind: "wine",
		PriceMinor: 1000, Currency: "RUB", InStock: true,
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	u := mustUser(t, st, email)
	if err := st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: qty}}); err != nil {
		t.Fatalf("ReplaceCart: %v", err)
	}
	return pr, u.ID
}

func TestPostgresShopsStockSeed(t *testing.T) {
	st := newTestPostgres(t)
	// Migration 0003 pre-seeds the roster, so Go SeedShops is a no-op that
	// also proves the migration UUIDs equal the Go deterministic IDs (a
	// mismatch would surface as 6 shops below).
	if n := st.SeedShops(); n != 0 {
		t.Fatalf("SeedShops = %d, want 0 (migration pre-seeded)", n)
	}
	shops := st.ListShops()
	if len(shops) != 3 {
		t.Fatalf("ListShops = %d, want 3", len(shops))
	}
	if n := st.SeedShops(); n != 0 {
		t.Fatalf("second SeedShops = %d, want 0", n)
	}
	names := map[string]bool{}
	for _, sh := range shops {
		if sh.City != "Moscow" || sh.Name == "" || sh.AddressLine == "" {
			t.Fatalf("bad shop row: %+v", sh)
		}
		names[sh.Name] = true
	}
	for _, want := range []string{"Alkogoose — Tverskaya", "Alkogoose — Sever", "Alkogoose — Yug"} {
		if !names[want] {
			t.Fatalf("missing shop %q in %+v", want, shops)
		}
	}
	pr := mustProduct(t, st, "PGSTK-1")
	for _, sh := range shops {
		if q := st.StockOf(pr.ID, sh.ID); q < 3 || q > 12 {
			t.Fatalf("StockOf = %d, want 3..12", q)
		}
	}
}
func TestPostgresPaymentDecrementsAndRefuses(t *testing.T) {
	st := newTestPostgres(t)
	pr, buyer := pgSeedShopFixtures(t, st, "pgdec@x.t", "PGDEC-1", 2)
	o, err := st.CreateOrderFromCart(buyer, "line", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.ShopID == "" {
		t.Fatal("order must carry a ShopID")
	}
	before := st.StockOf(pr.ID, o.ShopID)
	pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.MarkPaymentSucceeded(pay.ID, "ext-1"); err != nil {
		t.Fatal(err)
	}
	if got := st.StockOf(pr.ID, o.ShopID); got != before-2 {
		t.Fatalf("stock after pay = %d, want %d", got, before-2)
	}

	// Oversized cart: creation succeeds, payment refuses atomically.
	u2 := mustUser(t, st, "pgshort@x.t")
	if err := st.ReplaceCart(u2.ID, []store.CartLine{{ProductID: pr.ID, Qty: 100}}); err != nil {
		t.Fatal(err)
	}
	o2, err := st.CreateOrderFromCart(u2.ID, "line", "")
	if err != nil {
		t.Fatalf("creation must never fail on stock: %v", err)
	}
	pay2, err := st.CreatePayment(o2.ID, o2.TotalMinor, o2.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	before2 := st.StockOf(pr.ID, o2.ShopID)
	if err := st.MarkPaymentSucceeded(pay2.ID, "ext-1"); !errors.Is(err, store.ErrInsufficientStock) {
		t.Fatalf("MarkPaymentSucceeded = %v, want ErrInsufficientStock", err)
	}
	if got, _ := st.PaymentByID(pay2.ID); got.Status != "pending" {
		t.Fatalf("payment status = %q, want pending", got.Status)
	}
	if got := st.StockOf(pr.ID, o2.ShopID); got != before2 {
		t.Fatalf("stock changed on refused payment: %d -> %d", before2, got)
	}
}

func TestPostgresOversellConcurrencyOneWinner(t *testing.T) {
	st := newTestPostgres(t)
	pr, buyer := pgSeedShopFixtures(t, st, "pgrace@x.t", "PGRACE-1", 1)
	probe, err := st.CreateOrderFromCart(buyer, "line", "")
	if err != nil {
		t.Fatal(err)
	}
	shop := probe.ShopID
	for st.StockOf(pr.ID, shop) > 1 {
		d := mustUser(t, st, fmt.Sprintf("pgdrain-%d@x.t", st.StockOf(pr.ID, shop)))
		if err := st.ReplaceCart(d.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}}); err != nil {
			t.Fatal(err)
		}
		o, err := st.CreateOrderFromCart(d.ID, "line", "")
		if err != nil {
			t.Fatal(err)
		}
		if o.ShopID != shop {
			continue
		}
		pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
		if err != nil {
			t.Fatal(err)
		}
		if err := st.MarkPaymentSucceeded(pay.ID, "ext"); err != nil {
			t.Fatal(err)
		}
	}
	if q := st.StockOf(pr.ID, shop); q != 1 {
		t.Fatalf("setup: stock = %d, want 1", q)
	}

	const racers = 8
	pays := make([]store.Payment, racers)
	for i := range pays {
		u := mustUser(t, st, fmt.Sprintf("pgracer-%d@x.t", i))
		if err := st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}}); err != nil {
			t.Fatal(err)
		}
		o, err := st.CreateOrderFromCart(u.ID, "line", "")
		if err != nil {
			t.Fatal(err)
		}
		if o.ShopID != shop {
			t.Fatalf("racer assigned to %s, want contested %s", o.ShopID, shop)
		}
		pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
		if err != nil {
			t.Fatal(err)
		}
		pays[i] = pay
	}
	var wg sync.WaitGroup
	errs := make([]error, racers)
	for i := range pays {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = st.MarkPaymentSucceeded(pays[i].ID, "ext")
		}(i)
	}
	wg.Wait()
	won, lost := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			won++
		case errors.Is(err, store.ErrInsufficientStock):
			lost++
		default:
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if won != 1 || lost != racers-1 {
		t.Fatalf("won=%d lost=%d, want won=1 lost=%d", won, lost, racers-1)
	}
	if q := st.StockOf(pr.ID, shop); q != 0 {
		t.Fatalf("stock = %d, want 0 (never negative)", q)
	}
}

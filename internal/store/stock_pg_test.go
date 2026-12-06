package store_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

// pgSeedShopFixtures seeds shops + one product and returns a buyer with a
// sized cart. Test DBs already carry the 3 shops from migration 0003, so
// SeedShops backfills idempotently here.
func pgSeedShopFixtures(
	t *testing.T,
	st *store.Postgres,
	email, sku string,
	qty int,
) (store.Product, string) {
	t.Helper()
	st.SeedShops()
	if shops := st.ListShops(); len(shops) != 3 {
		t.Fatalf("ListShops = %d, want 3", len(shops))
	}
	pr, err := st.CreateProduct(store.Product{
		ID: "", SKU: sku, Name: "Prod " + sku, Description: "", Kind: "wine",
		Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 1000,
		Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	})
	if err != nil {
		t.Fatalf("CreateProduct: %v", err)
	}
	u := mustUser(t, st, email)
	shops := st.ListShops()
	err = st.SetCartShop(u.ID, shops[0].ID)
	if err != nil {
		t.Fatalf("SetCartShop: %v", err)
	}
	err = st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: qty}})
	if err != nil {
		t.Fatalf("ReplaceCart: %v", err)
	}

	return pr, u.ID
}

func TestPostgresCancelledOrderRejectsLatePayment(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	p, user := pgSeedShopFixtures(t, st, "late@x.t", "PG-LATE", 1)
	o, err := st.CreateOrderFromCart(user, "")
	if err != nil {
		t.Fatal(err)
	}
	pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.CancelOrder(user, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	before := st.StockOf(p.ID, o.ShopID)
	for range 2 {
		err = st.MarkPaymentSucceeded(pay.ID, "late")
		if !errors.Is(err, store.ErrConflict) {
			t.Fatalf("late success = %v, want conflict", err)
		}
	}
	got, err := st.OrderByID(o.ID)
	if err != nil || got.Status != "cancelled" {
		t.Fatalf("order = %+v, err = %v", got, err)
	}
	gotPay, err := st.PaymentByID(pay.ID)
	if err != nil || gotPay.Status != "pending" {
		t.Fatalf("payment = %+v, err = %v", gotPay, err)
	}
	if got := st.StockOf(p.ID, o.ShopID); got != before {
		t.Fatalf("stock = %d, want %d", got, before)
	}
}

func TestPostgresShopsStockSeed(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
	st := newTestPostgres(t)
	pr, buyer := pgSeedShopFixtures(t, st, "pgdec@x.t", "PGDEC-1", 2)
	shop := st.CartShopOf(buyer)
	o, err := st.CreateOrderFromCart(buyer, "")
	if err != nil {
		t.Fatal(err)
	}
	if o.ShopID != shop {
		t.Fatalf("order ShopID = %q, want picked %q", o.ShopID, shop)
	}
	before := st.StockOf(pr.ID, o.ShopID)
	pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	err = st.MarkPaymentSucceeded(pay.ID, "ext-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := st.StockOf(pr.ID, o.ShopID); got != before-2 {
		t.Fatalf("stock after pay = %d, want %d", got, before-2)
	}

	// Oversized cart: the write is refused with the dead line and live count.
	u2 := mustUser(t, st, "pgshort@x.t")
	err = st.SetCartShop(u2.ID, shop)
	if err != nil {
		t.Fatal(err)
	}
	err = st.ReplaceCart(
		u2.ID,
		[]store.CartLine{{ProductID: pr.ID, Qty: 100}},
	)
	werr, _ := errors.AsType[*store.InsufficientStockError](err)
	if werr == nil {
		t.Fatalf("ReplaceCart = %v, want *InsufficientStockError", err)
	} else if len(werr.Items) != 1 || werr.Items[0].ProductID != pr.ID ||
		werr.Items[0].Want != 100 {
		t.Fatalf("dead lines = %+v", werr.Items)
	}
	if len(st.CartOf(u2.ID)) != 0 {
		t.Fatal("refused cart write must persist nothing")
	}
}

func TestPostgresOversellConcurrencyOneWinner(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	pr, buyer := pgSeedShopFixtures(t, st, "pgrace@x.t", "PGRACE-1", 1)
	probe, err := st.CreateOrderFromCart(buyer, "")
	if err != nil {
		t.Fatal(err)
	}
	shop := probe.ShopID
	for st.StockOf(pr.ID, shop) > 1 {
		d := mustUser(t, st, fmt.Sprintf("pgdrain-%d@x.t", st.StockOf(pr.ID, shop)))
		err := st.SetCartShop(d.ID, shop)
		if err != nil {
			t.Fatal(err)
		}
		err = st.ReplaceCart(d.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
		if err != nil {
			t.Fatal(err)
		}
		o, err := st.CreateOrderFromCart(d.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		if o.ShopID != shop {
			t.Fatalf("drain order on %s, want contested %s", o.ShopID, shop)
		}
		pay, err := st.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
		if err != nil {
			t.Fatal(err)
		}
		err = st.MarkPaymentSucceeded(pay.ID, "ext")
		if err != nil {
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
		err := st.SetCartShop(u.ID, shop)
		if err != nil {
			t.Fatal(err)
		}
		err = st.ReplaceCart(u.ID, []store.CartLine{{ProductID: pr.ID, Qty: 1}})
		if err != nil {
			t.Fatal(err)
		}
		o, err := st.CreateOrderFromCart(u.ID, "")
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

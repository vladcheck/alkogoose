package store_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

func seedShopProduct(t *testing.T, s *store.Memory, sku string) store.Product {
	t.Helper()

	return s.SeedProduct(store.Product{
		ID: "", SKU: sku, Name: "Prod " + sku, Description: "", Kind: "wine",
		Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 1000,
		Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	})
}

func TestSeedShopsDeterministic(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	if n := s.SeedShops(); n != 3 {
		t.Fatalf("SeedShops = %d, want 3", n)
	}
	if n := s.SeedShops(); n != 0 {
		t.Fatalf("second SeedShops = %d, want 0 (idempotent)", n)
	}
	shops := s.ListShops()
	if len(shops) != 3 {
		t.Fatalf("ListShops = %d, want 3", len(shops))
	}
	for _, sh := range shops {
		if sh.City != "Moscow" || sh.Name == "" || sh.AddressLine == "" || sh.ID == "" {
			t.Fatalf("bad shop row: %+v", sh)
		}
	}
}

func TestStockSeededEverywhere(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "STK-1")
	for _, sh := range s.ListShops() {
		q := s.StockOf(p.ID, sh.ID)
		if q < 3 || q > 12 {
			t.Fatalf("StockOf(%s) = %d, want 3..12", sh.Name, q)
		}
	}
}

func TestPaymentDecrementsStockExactly(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "DEC-1")
	shop := mustPickShop(t, s, "u1")
	err := s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 2}})
	if err != nil {
		t.Fatal(err)
	}
	o, err := s.CreateOrderFromCart("u1", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.ShopID != shop {
		t.Fatalf("order ShopID = %q, want picked %q", o.ShopID, shop)
	}
	before := s.StockOf(p.ID, o.ShopID)
	pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	err = s.MarkPaymentSucceeded(pay.ID, "ext-1")
	if err != nil {
		t.Fatal(err)
	}
	if got := s.StockOf(p.ID, o.ShopID); got != before-2 {
		t.Fatalf("stock after pay = %d, want %d", got, before-2)
	}
}

func TestCancelledOrderRejectsLatePayment(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "CANCEL-LATE")
	shop := mustPickShop(t, s, "late-user")
	err := s.ReplaceCart("late-user", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	o, err := s.CreateOrderFromCart("late-user", "")
	if err != nil {
		t.Fatal(err)
	}
	pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CancelOrder("late-user", o.ID)
	if err != nil {
		t.Fatal(err)
	}
	before := s.StockOf(p.ID, shop)
	for range 2 {
		err = s.MarkPaymentSucceeded(pay.ID, "late")
		if !errors.Is(err, store.ErrConflict) {
			t.Fatalf("late success = %v, want conflict", err)
		}
	}
	got, err := s.OrderByID(o.ID)
	if err != nil || got.Status != "cancelled" {
		t.Fatalf("order = %+v, err = %v", got, err)
	}
	gotPay, err := s.PaymentByID(pay.ID)
	if err != nil || gotPay.Status != "pending" {
		t.Fatalf("payment = %+v, err = %v", gotPay, err)
	}
	if got := s.StockOf(p.ID, shop); got != before {
		t.Fatalf("stock = %d, want %d", got, before)
	}
}

func TestPaymentInsufficientStock409(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "SHORT-1")
	shop := mustPickShop(t, s, "u1")
	// Cart holds more than the picked shop has (rule caps at 12): the
	// write is refused with the dead line and live count, nothing persists.
	err := s.ReplaceCart(
		"u1",
		[]store.CartLine{{ProductID: p.ID, Qty: 100}},
	)
	if !errors.Is(
		err,
		store.ErrInsufficientStock,
	) {
		t.Fatalf("ReplaceCart = %v, want ErrInsufficientStock", err)
	}
	err = s.ReplaceCart(
		"u1",
		[]store.CartLine{{ProductID: p.ID, Qty: 100}},
	)
	werr, _ := errors.AsType[*store.InsufficientStockError](err)
	if werr == nil {
		t.Fatalf("ReplaceCart = %v, want *InsufficientStockError", err)
	} else if len(werr.Items) != 1 || werr.Items[0].ProductID != p.ID || werr.Items[0].Want != 100 ||
		werr.Items[0].Have != s.StockOf(p.ID, shop) {
		t.Fatalf("dead lines = %+v", werr.Items)
	}
	if len(s.CartOf("u1")) != 0 {
		t.Fatal("refused cart write must persist nothing")
	}
	// A stock race that opens between a fitting write and order creation
	// refuses the order before anything is written, naming dead lines.
	have := s.StockOf(p.ID, shop)
	err = s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: have}})
	if err != nil {
		t.Fatal(err)
	}
	drainer := "drainer"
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
	do, err := s.CreateOrderFromCart(drainer, "")
	if err != nil {
		t.Fatal(err)
	}
	dpay, err := s.CreatePayment(do.ID, do.TotalMinor, do.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	err = s.MarkPaymentSucceeded(dpay.ID, "ext-drain")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateOrderFromCart("u1", "")
	cerr, _ := errors.AsType[*store.InsufficientStockError](err)
	if cerr == nil {
		t.Fatalf("CreateOrderFromCart = %v, want *InsufficientStockError", err)
	} else if len(cerr.Items) != 1 || cerr.Items[0].Name != p.Name || cerr.Items[0].Want != have || cerr.Items[0].Have != 1 {
		t.Fatalf(
			"dead lines = %+v, want the short line named with want=%d have=1",
			cerr.Items,
			have,
		)
	}
	if len(s.OrdersOf("u1")) != 0 {
		t.Fatal("refused creation must write nothing")
	}
}

func TestOversellConcurrencyOneWinner(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "RACE-1")
	shop := mustPickShop(t, s, "probe")
	// Buyers contest one shop: drain it to a single unit through orders
	// pinned to that shop.
	err := s.ReplaceCart("probe", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateOrderFromCart("probe", "")
	if err != nil {
		t.Fatal(err)
	}
	for s.StockOf(p.ID, shop) > 1 {
		buyer := fmt.Sprintf("drain-%d", s.StockOf(p.ID, shop))
		err := s.SetCartShop(buyer, shop)
		if err != nil {
			t.Fatal(err)
		}
		err = s.ReplaceCart(buyer, []store.CartLine{{ProductID: p.ID, Qty: 1}})
		if err != nil {
			t.Fatal(err)
		}
		o, err := s.CreateOrderFromCart(buyer, "")
		if err != nil {
			t.Fatal(err)
		}
		if o.ShopID != shop {
			t.Fatalf("drain order on %s, want contested %s", o.ShopID, shop)
		}
		pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
		if err != nil {
			t.Fatal(err)
		}
		err = s.MarkPaymentSucceeded(pay.ID, "ext")
		if err != nil {
			t.Fatal(err)
		}
	}
	if q := s.StockOf(p.ID, shop); q != 1 {
		t.Fatalf("setup: stock = %d, want 1", q)
	}

	const racers = 8
	pays := make([]store.Payment, racers)
	orders := make([]store.Order, racers)
	for i := range pays {
		buyer := fmt.Sprintf("racer-%d", i)
		err := s.SetCartShop(buyer, shop)
		if err != nil {
			t.Fatal(err)
		}
		err = s.ReplaceCart(buyer, []store.CartLine{{ProductID: p.ID, Qty: 1}})
		if err != nil {
			t.Fatal(err)
		}
		// Every racer is pinned to the contested shop.
		o, err := s.CreateOrderFromCart(buyer, "")
		if err != nil {
			t.Fatal(err)
		}
		if o.ShopID != shop {
			t.Fatalf("racer assigned to %s, want contested %s", o.ShopID, shop)
		}
		pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
		if err != nil {
			t.Fatal(err)
		}
		pays[i] = pay
		orders[i] = o
	}
	var wg sync.WaitGroup
	errs := make([]error, racers)
	for i := range pays {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = s.MarkPaymentSucceeded(pays[i].ID, "ext")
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
	if q := s.StockOf(p.ID, shop); q != 0 {
		t.Fatalf("stock = %d, want 0 (never negative)", q)
	}
	for i, err := range errs {
		got, oerr := s.OrderByID(orders[i].ID)
		if oerr != nil {
			t.Fatal(oerr)
		}
		if err == nil && got.Status != "paid" {
			t.Fatalf("winner status = %q, want paid", got.Status)
		}
		if errors.Is(err, store.ErrInsufficientStock) && got.Status != "unpayable" {
			t.Fatalf("loser status = %q, want unpayable", got.Status)
		}
	}
}

func TestInactiveProductCannotBeAddedAndSyncRemovesIt(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "INACTIVE")
	mustPickShop(t, s, "inactive-user")
	lines := []store.CartLine{{ProductID: p.ID, Qty: 1}}
	err := s.ReplaceCart("inactive-user", lines)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.UpdateProduct(p.ID, func(p *store.Product) { p.InStock = false })
	if err != nil {
		t.Fatal(err)
	}
	_, after, changes := s.SyncCart("inactive-user")
	if len(after) != 0 || len(changes) != 1 {
		t.Fatalf("sync: after=%v changes=%v", after, changes)
	}
	err = s.ReplaceCart("inactive-user", lines)
	if err == nil {
		t.Fatal("inactive product accepted")
	}
}

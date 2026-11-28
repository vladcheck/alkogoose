package store_test

import (
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func seedShopProduct(t *testing.T, s *store.Memory, sku string) store.Product {
	t.Helper()
	return s.SeedProduct(store.Product{
		SKU: sku, Name: "Prod " + sku, Kind: "wine",
		PriceMinor: 1000, Currency: "RUB", InStock: true,
	})
}

func TestSeedShopsDeterministic(t *testing.T) {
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
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "DEC-1")
	if err := s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 2}}); err != nil {
		t.Fatal(err)
	}
	o, err := s.CreateOrderFromCart("u1", "line", "")
	if err != nil {
		t.Fatal(err)
	}
	if o.ShopID == "" {
		t.Fatal("order must carry a ShopID")
	}
	before := s.StockOf(p.ID, o.ShopID)
	pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MarkPaymentSucceeded(pay.ID, "ext-1"); err != nil {
		t.Fatal(err)
	}
	if got := s.StockOf(p.ID, o.ShopID); got != before-2 {
		t.Fatalf("stock after pay = %d, want %d", got, before-2)
	}
}

func TestPaymentInsufficientStock409(t *testing.T) {
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "SHORT-1")
	// Cart holds more than any shop can have (rule caps at 12); creation
	// must still succeed, payment must refuse atomically.
	if err := s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 100}}); err != nil {
		t.Fatal(err)
	}
	o, err := s.CreateOrderFromCart("u1", "line", "")
	if err != nil {
		t.Fatalf("creation must never fail on stock: %v", err)
	}
	pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	before := s.StockOf(p.ID, o.ShopID)
	if err := s.MarkPaymentSucceeded(pay.ID, "ext-1"); !errors.Is(err, store.ErrInsufficientStock) {
		t.Fatalf("MarkPaymentSucceeded = %v, want ErrInsufficientStock", err)
	}
	if got, _ := s.PaymentByID(pay.ID); got.Status != "pending" {
		t.Fatalf("payment status = %q, want pending", got.Status)
	}
	if got := s.StockOf(p.ID, o.ShopID); got != before {
		t.Fatalf("stock changed on refused payment: %d -> %d", before, got)
	}
}

func TestOversellConcurrencyOneWinner(t *testing.T) {
	s := store.NewMemory()
	s.SeedShops()
	p := seedShopProduct(t, s, "RACE-1")
	// Drain every shop except one unit at the order's shop by buying stock
	// down: simplest is to buy from the assigned shop until 1 left.
	if err := s.ReplaceCart("probe", []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	probe, err := s.CreateOrderFromCart("probe", "line", "")
	if err != nil {
		t.Fatal(err)
	}
	shop := probe.ShopID
	for s.StockOf(p.ID, shop) > 1 {
		buyer := fmt.Sprintf("drain-%d", s.StockOf(p.ID, shop))
		if err := s.ReplaceCart(buyer, []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
			t.Fatal(err)
		}
		o, err := s.CreateOrderFromCart(buyer, "line", "")
		if err != nil {
			t.Fatal(err)
		}
		if o.ShopID != shop {
			continue // another shop fulfilled; keep draining ours via direct pays below
		}
		pay, err := s.CreatePayment(o.ID, o.TotalMinor, o.Currency, "stub")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.MarkPaymentSucceeded(pay.ID, "ext"); err != nil {
			t.Fatal(err)
		}
	}
	if q := s.StockOf(p.ID, shop); q != 1 {
		t.Fatalf("setup: stock = %d, want 1", q)
	}

	const racers = 8
	pays := make([]store.Payment, racers)
	for i := range pays {
		buyer := fmt.Sprintf("racer-%d", i)
		if err := s.ReplaceCart(buyer, []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
			t.Fatal(err)
		}
		// Force every racer onto the contested shop.
		o, err := s.CreateOrderFromCart(buyer, "line", "")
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
}

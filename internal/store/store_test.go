package store_test

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func mustPickShop(t *testing.T, st store.Store, userID string) string {
	t.Helper()
	st.SeedShops()
	shops := st.ListShops()
	if len(shops) == 0 {
		t.Fatal("no shops after SeedShops")
	}
	if err := st.SetCartShop(userID, shops[0].ID); err != nil {
		t.Fatal(err)
	}
	return shops[0].ID
}

func TestMemoryUserCRUD(t *testing.T) {
	s := store.NewMemory()
	u, err := s.CreateUser("a@b.c", "hash", "buyer")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	got, err := s.UserByID(u.ID)
	if err != nil {
		t.Fatalf("UserByID: %v", err)
	}
	if got.Email != "a@b.c" {
		t.Fatalf("Email = %q", got.Email)
	}
	if _, err := s.UserByEmail("a@b.c"); err != nil {
		t.Fatalf("UserByEmail: %v", err)
	}
	if _, err := s.CreateUser("a@b.c", "h2", "buyer"); err == nil {
		t.Fatal("expected duplicate email error")
	}
}

func TestMemoryCatalogAndCart(t *testing.T) {
	s := store.NewMemory()
	p := s.SeedProduct(store.Product{
		SKU: "W-1", Name: "Red Wine", Kind: "wine", Brand: "B",
		PriceMinor: 1000, Currency: "RUB", InStock: true,
		Tags: []string{"dry", "red"},
	})
	list, total := s.ListProducts(store.ProductFilter{}, 1, 20)
	if total != 1 || len(list) != 1 {
		t.Fatalf("ListProducts = %d/%d", len(list), total)
	}
	if _, err := s.ProductByID("nope"); err == nil {
		t.Fatal("expected not-found")
	}
	if err := s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 2}}); err != nil {
		t.Fatalf("ReplaceCart: %v", err)
	}
	cart := s.CartOf("u1")
	if len(cart) != 1 || cart[0].Qty != 2 {
		t.Fatalf("CartOf = %+v", cart)
	}
	s.ClearCart("u1")
	if len(s.CartOf("u1")) != 0 {
		t.Fatal("expected empty cart")
	}
}

func TestMemoryOrdersPayments(t *testing.T) {
	s := store.NewMemory()
	p := s.SeedProduct(store.Product{SKU: "B-1", Name: "Beer", Kind: "beer", PriceMinor: 200, Currency: "RUB", InStock: true})
	mustPickShop(t, s, "u1")
	_ = s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 3}})
	o, err := s.CreateOrderFromCart("u1", "slot")
	if err != nil {
		t.Fatalf("CreateOrderFromCart: %v", err)
	}
	if o.TotalMinor != 600 {
		t.Fatalf("TotalMinor = %d", o.TotalMinor)
	}
	if len(s.CartOf("u1")) != 1 {
		t.Fatal("cart must survive order creation (cleared on payment)")
	}
	s.NotePaymentSucceeded(o.ID)
	if len(s.CartOf("u1")) != 0 {
		t.Fatal("cart must be cleared after payment")
	}
	if _, err := s.CreateOrderFromCart("u1", "s"); err == nil {
		t.Fatal("expected empty-cart error")
	}
	pay, err := s.CreatePayment(o.ID, 600, "RUB", "stub")
	if err != nil {
		t.Fatalf("CreatePayment: %v", err)
	}
	if err := s.MarkPaymentSucceeded(pay.ID, "ext-1"); err != nil {
		t.Fatalf("MarkPaymentSucceeded: %v", err)
	}
	got, _ := s.OrderByID(o.ID)
	if got.Status != "paid" {
		t.Fatalf("Status = %q", got.Status)
	}
}

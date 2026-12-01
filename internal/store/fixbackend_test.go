package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func seedProd(t *testing.T, s *store.Memory) store.Product {
	t.Helper()

	return s.SeedProduct(
		store.Product{
			ID: "", SKU: "T-" + t.Name(), Name: "T", Description: "", Kind: "wine", Brand: "",
			AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
}

func TestSlotBusyAndSuggest(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := seedProd(t, s)
	slot := "10:00–12:00"
	mustPickShop(t, s, "u1")
	_ = s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	o, err := s.CreateOrderFromCart("u1", slot)
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	_ = s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	_, err = s.CreateOrderFromCart("u1", slot)
	if !errors.Is(err, store.ErrSlotBusy) {
		t.Fatalf("second create must be ErrSlotBusy, got %v", err)
	}
	if got := s.SuggestSlot(slot); got != "12:00–14:00" {
		t.Fatalf("SuggestSlot = %q", got)
	}
	if got := s.SuggestSlot("18:00–20:00"); got != "10:00–12:00" {
		t.Fatalf("wrap SuggestSlot = %q", got)
	}
	if got := s.SuggestSlot("nope"); got != "10:00–12:00" {
		t.Fatalf("unknown SuggestSlot = %q", got)
	}
	_, err = s.CancelOrder("u1", o.ID)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	_ = s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	_, err = s.CreateOrderFromCart("u1", slot)
	if err != nil {
		t.Fatalf("create after cancel: %v", err)
	}
	_ = s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	_, err = s.CreateOrderFromCart("u1", "")
	if err != nil {
		t.Fatalf("empty slot must always succeed: %v", err)
	}
}

func TestNotePaymentSucceededClearsCart(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := seedProd(t, s)
	mustPickShop(t, s, "u1")
	_ = s.ReplaceCart("u1", []store.CartLine{{ProductID: p.ID, Qty: 2}})
	o, err := s.CreateOrderFromCart("u1", "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if c := s.CartOf("u1"); len(c) != 1 || c[0].Qty != 2 {
		t.Fatalf("cart must survive order creation: %+v", c)
	}
	pay, _ := s.CreatePayment(o.ID, 200, "RUB", "stub")
	err = s.MarkPaymentSucceeded(pay.ID, "ext")
	if err != nil {
		t.Fatal(err)
	}
	s.NotePaymentSucceeded(o.ID)
	if len(s.CartOf("u1")) != 0 {
		t.Fatal("cart must be cleared after payment")
	}
	s.NotePaymentSucceeded(o.ID) // idempotent no-op
}

func TestDeleteUser(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	u, _ := s.CreateUser("del@x.t", "h", auth.BuyerRole)
	s.UpdateProfile(u.ID, func(pp *store.Profile) { pp.FullName = "Gone" })
	s.AddAddress(
		store.Address{
			UserID:    u.ID,
			Label:     "home",
			Line:      "A",
			ID:        "",
			City:      "",
			Postal:    "",
			IsDefault: false,
		},
	)
	p := seedProd(t, s)
	mustPickShop(t, s, u.ID)
	_ = s.ReplaceCart(u.ID, []store.CartLine{{ProductID: p.ID, Qty: 1}})
	o, err := s.CreateOrderFromCart(u.ID, "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	err = s.DeleteUser(u.ID)
	if err != nil {
		t.Fatalf("DeleteUser: %v", err)
	}
	_, err = s.UserByID(u.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("UserByID must 404, got %v", err)
	}
	if len(s.CartOf(u.ID)) != 0 {
		t.Fatal("cart must be gone")
	}
	_, err = s.OrderByID(o.ID)
	if err != nil {
		t.Fatalf("order history must survive: %v", err)
	}
	if len(s.OrdersOf(u.ID)) != 1 {
		t.Fatal("OrdersOf must still list the order")
	}
	err = s.DeleteUser(u.ID)
	if !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("second delete must 404, got %v", err)
	}
}

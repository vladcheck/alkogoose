package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

// Ticket #8 + #13: creation uses the cart's picked shop (auto-assign gone),
// the address snapshot comes from the shop, and unfulfillable orders are
// refused before anything is written.
func TestOrderCreationUsesPickedShop(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(
		store.Product{
			ID: "", SKU: "ORD-SHOP-1", Name: "Order Wine", Description: "", Kind: "wine", Brand: "",
			AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 700,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	shop := mustPickShop(t, s, "u")
	err := s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var want string
	for _, sh := range s.ListShops() {
		if sh.ID == shop {
			want = sh.AddressLine
		}
	}
	o, err := s.CreateOrderFromCart("u", "10:00–12:00")
	if err != nil {
		t.Fatal(err)
	}
	if o.ShopID != shop {
		t.Fatalf("order ShopID = %q, want picked %q", o.ShopID, shop)
	}
	if o.AddressLine != want || want == "" {
		t.Fatalf("order address = %q, want shop snapshot %q", o.AddressLine, want)
	}
	if o.Slot != "10:00–12:00" {
		t.Fatalf("slot = %q, want the pickup window kept", o.Slot)
	}
}

func TestOrderCreationRequiresShop(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(
		store.Product{
			ID:          "",
			SKU:         "ORD-SHOP-2",
			Name:        "No Shop Wine",
			Description: "",
			Kind:        "wine",
			Brand:       "",
			AbvBp:       0,
			VolumeMl:    0,
			VintageYear: 0,
			PriceMinor:  100,
			Currency:    "RUB",
			Tags:        nil,
			PhotoURLs:   nil,
			InStock:     true,
			CreatedAt:   time.Time{},
		},
	)
	err := s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateOrderFromCart("u", "")
	if !errors.Is(err, store.ErrNoShop) {
		t.Fatalf("creation without picked shop = %v, want ErrNoShop", err)
	}
	if len(s.OrdersOf("u")) != 0 {
		t.Fatal("refused creation must write nothing")
	}
}

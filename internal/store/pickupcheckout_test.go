package store_test

import (
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

// Ticket #13: the order address snapshot comes from the picked shop;
// saved addresses are untouched by checkout.
func TestPickupCheckoutAddressFromShop(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	u, _ := s.CreateUser("pickup@x.t", "h", auth.BuyerRole)
	s.AddAddress(
		store.Address{
			UserID:    u.ID,
			Label:     "home",
			Line:      "Home 1",
			City:      "Moscow",
			IsDefault: true,
			ID:        "",
			Postal:    "",
		},
	)
	before := s.AddressesOf(u.ID)
	p := s.SeedProduct(
		store.Product{
			ID: "", SKU: "PICK-1", Name: "Pickup Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 100,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	shop := mustPickShop(t, s, u.ID)
	err := s.ReplaceCart(u.ID, []store.CartLine{{ProductID: p.ID, Qty: 1}})
	if err != nil {
		t.Fatal(err)
	}
	var want string
	for _, sh := range s.ListShops() {
		if sh.ID == shop {
			want = sh.AddressLine
		}
	}
	o, err := s.CreateOrderFromCart(u.ID, "18:00–20:00")
	if err != nil {
		t.Fatal(err)
	}
	if o.AddressLine != want || want == "" {
		t.Fatalf("order address = %q, want shop snapshot %q", o.AddressLine, want)
	}
	after := s.AddressesOf(u.ID)
	if len(after) != len(before) || after[0].Line != before[0].Line {
		t.Fatalf("saved addresses changed: %+v", after)
	}
}

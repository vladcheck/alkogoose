package store_test

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

// Ticket #13: the order address snapshot comes from the picked shop;
// saved addresses are untouched by checkout.
func TestPickupCheckoutAddressFromShop(t *testing.T) {
	s := store.NewMemory()
	u, _ := s.CreateUser("pickup@x.t", "h", "buyer")
	s.AddAddress(store.Address{UserID: u.ID, Label: "home", Line: "Home 1", City: "Moscow", IsDefault: true})
	before := s.AddressesOf(u.ID)
	p := s.SeedProduct(store.Product{SKU: "PICK-1", Name: "Pickup Wine", Kind: "wine", PriceMinor: 100, Currency: "RUB", InStock: true})
	shop := mustPickShop(t, s, u.ID)
	if err := s.ReplaceCart(u.ID, []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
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

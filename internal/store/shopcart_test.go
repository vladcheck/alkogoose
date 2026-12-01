package store_test

import (
	"errors"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

// Ticket #7: the cart carries a picked shop; writes above that shop's live
// stock are rejected with live counts (no silent clamp); switching shops
// wipes all lines (no carry-over).
func TestCartShopPickWipeAndReject(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	p := s.SeedProduct(
		store.Product{
			ID: "", SKU: "SHOP-1", Name: "Shop Wine", Description: "", Kind: "wine",
			Brand: "", AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: 500,
			Currency: "RUB", Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	s.SeedShops()
	shops := s.ListShops()
	shopA, shopB := shops[0].ID, shops[1].ID

	// Without a picked shop there is no stock context to check against.
	if err := s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 100}}); err != nil {
		t.Fatalf("shopless write: %v", err)
	}
	if got := s.CartShopOf("u"); got != "" {
		t.Fatalf("CartShopOf = %q, want empty", got)
	}
	if err := s.SetCartShop("u", "no-such-shop"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("SetCartShop unknown = %v, want ErrNotFound", err)
	}
	if err := s.SetCartShop("u", shopA); err != nil {
		t.Fatal(err)
	}
	if got := s.CartShopOf("u"); got != shopA {
		t.Fatalf("CartShopOf = %q, want %q", got, shopA)
	}
	// Fitting writes pass; over-qty is refused naming the line and live
	// count, persisting nothing.
	if err := s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	have := s.StockOf(p.ID, shopA)
	var werr *store.InsufficientStockError
	if err := s.ReplaceCart(
		"u",
		[]store.CartLine{{ProductID: p.ID, Qty: have + 1}},
	); !errors.As(
		err,
		&werr,
	) {
		t.Fatalf("ReplaceCart over-qty = %v, want *InsufficientStockError", err)
	}
	if len(werr.Items) != 1 || werr.Items[0].ProductID != p.ID || werr.Items[0].Name != p.Name ||
		werr.Items[0].Want != have+1 || werr.Items[0].Have != have {
		t.Fatalf("dead lines = %+v", werr.Items)
	}
	if cart := s.CartOf("u"); len(cart) != 1 || cart[0].Qty != 1 {
		t.Fatalf("refused write must persist nothing, cart = %+v", cart)
	}
	// Switching shops wipes all lines; re-picking the same shop keeps them.
	if err := s.SetCartShop("u", shopB); err != nil {
		t.Fatal(err)
	}
	if len(s.CartOf("u")) != 0 {
		t.Fatal("shop switch must wipe lines")
	}
	if got := s.CartShopOf("u"); got != shopB {
		t.Fatalf("CartShopOf = %q, want %q", got, shopB)
	}
	if err := s.ReplaceCart("u", []store.CartLine{{ProductID: p.ID, Qty: 1}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCartShop("u", shopB); err != nil {
		t.Fatal(err)
	}
	if cart := s.CartOf("u"); len(cart) != 1 {
		t.Fatalf("same-shop pick must keep lines, cart = %+v", cart)
	}
	// Clearing the pick wipes too.
	if err := s.SetCartShop("u", ""); err != nil {
		t.Fatal(err)
	}
	if len(s.CartOf("u")) != 0 || s.CartShopOf("u") != "" {
		t.Fatal("clearing the pick must wipe lines and shop")
	}
}

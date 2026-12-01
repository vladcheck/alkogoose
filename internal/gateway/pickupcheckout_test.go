package gateway

import (
	"net/http"
	"testing"
)

// Ticket #13: pickup checkout — the address snapshot comes from the picked
// shop (no address input on the order path); saved addresses are untouched.
func TestPickupCheckoutAddress(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "pickup@x.t")
	pid := firstCatalogID(t, s)
	if rec := doReq(t, s, http.MethodPost, "/v1/me/addresses", tok, map[string]any{
		"label": "home", "line": "Home 1", "city": "Moscow", "is_default": true,
	}); rec.Code != http.StatusCreated {
		t.Fatalf("address add code=%d body=%s", rec.Code, rec.Body.String())
	}
	shop := pickShop(t, s, tok)
	putCart(t, s, tok, pid)
	rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": "18:00–20:00"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create code=%d body=%s", rec.Code, rec.Body.String())
	}
	var o struct {
		AddressLine string `json:"address_line"`
		ShopID      string `json:"shop_id"`
		Slot        string `json:"slot"`
	}
	decodeBody(t, rec.Body.Bytes(), &o)
	var want string
	for _, sh := range s.Store.ListShops() {
		if sh.ID == shop {
			want = sh.AddressLine
		}
	}
	if o.ShopID != shop || o.AddressLine != want {
		t.Fatalf("order = %+v, want shop %q snapshot %q", o, shop, want)
	}
	if o.Slot != "18:00–20:00" {
		t.Fatalf("slot = %q, want the pickup window kept", o.Slot)
	}
	me := doReq(t, s, http.MethodGet, "/v1/me", tok, nil)
	var agg struct {
		Addresses []struct {
			Line string `json:"line"`
		} `json:"addresses"`
	}
	decodeBody(t, me.Body.Bytes(), &agg)
	if len(agg.Addresses) != 1 || agg.Addresses[0].Line != "Home 1" {
		t.Fatalf("saved addresses changed: %+v", agg.Addresses)
	}
	// address_line is not an order input: strict decode rejects it.
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders",
		tok,
		map[string]string{"address_line": "Home 1", "slot": ""},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("address input code=%d, want 400", rec.Code)
	}
}

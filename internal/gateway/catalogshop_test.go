package gateway

import (
	"net/http"
	"testing"
)

// Ticket #10: shop-scoped catalog listings attach live per-card stock
// hints; unscoped listings carry no availability signals at all.
func TestCatalogShopScopedHints(t *testing.T) {
	s := newTestServer()
	tok, _ := registerToken(t, s, "catshop@x.t")
	shop := pickShop(t, s, tok)
	list := func(query string) []map[string]any {
		t.Helper()
		rec := doReq(t, s, "GET", "/v1/catalog"+query, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/catalog%s code=%d body=%s", query, rec.Code, rec.Body.String())
		}
		var out struct {
			Items []map[string]any `json:"items"`
		}
		decodeBody(t, rec.Body.Bytes(), &out)
		return out.Items
	}
	plain := list("?page_size=100")
	if len(plain) == 0 {
		t.Fatal("catalog is empty")
	}
	for _, c := range plain {
		if _, ok := c["in_stock"]; ok {
			t.Fatalf("unscoped card carries in_stock: %v", c)
		}
		if _, ok := c["stock_qty"]; ok {
			t.Fatalf("unscoped card carries stock_qty: %v", c)
		}
	}
	scoped := list("?shop_id=" + shop + "&page_size=100")
	if len(scoped) != len(plain) {
		t.Fatalf("scoped listing changed item count: %d vs %d", len(scoped), len(plain))
	}
	byID := map[string]map[string]any{}
	for _, c := range scoped {
		id, _ := c["id"].(string)
		byID[id] = c
	}
	for _, c := range plain {
		id, _ := c["id"].(string)
		sc, ok := byID[id]
		if !ok {
			t.Fatalf("scoped listing dropped %q", id)
		}
		have := s.Store.StockOf(id, shop)
		stock, ok := sc["in_stock"].(bool)
		if !ok || stock != (have > 0) {
			t.Fatalf("card %q in_stock = %v, want %v (live %d)", id, sc["in_stock"], have > 0, have)
		}
		qty, ok := sc["stock_qty"].(float64)
		if !ok || int(qty) != have {
			t.Fatalf("card %q stock_qty = %v, want live %d", id, sc["stock_qty"], have)
		}
	}
	if rec := doReq(t, s, "GET", "/v1/catalog?shop_id=nope", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown shop_id code=%d, want 400", rec.Code)
	}
}

package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
)

func decodeBody(t *testing.T, recBody []byte, v any) {
	t.Helper()
	err := json.Unmarshal(recBody, v)
	if err != nil {
		t.Fatal(err)
	}
}

func firstTwoCatalogIDs(t *testing.T, s *Server) (string, string) {
	t.Helper()
	list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
	var cat struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	decodeBody(t, list.Body.Bytes(), &cat)
	if len(cat.Items) < 2 {
		t.Fatal("need at least two catalog products")
	}

	return cat.Items[0].ID, cat.Items[1].ID
}

// Ticket #7: the cart carries the picked shop readable alongside lines;
// over-qty writes are rejected with live counts; switching wipes lines.
func TestCartShopEndpoints(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "shopcart@x.t")
	pid := firstCatalogID(t, s)
	shops := s.Store.ListShops()

	get := doReq(t, s, http.MethodGet, "/v1/cart", tok, nil)
	var cv struct {
		ShopID string `json:"shop_id"`
		Items  []any  `json:"items"`
	}
	decodeBody(t, get.Body.Bytes(), &cv)
	if cv.ShopID != "" {
		t.Fatalf("fresh cart shop_id = %q, want empty", cv.ShopID)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tok,
		map[string]string{"shop_id": "nope"},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown shop code=%d, want 400", rec.Code)
	}
	rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tok,
		map[string]string{"shop_id": shops[0].ID},
	)
	if rec.Code != http.StatusOK {
		t.Fatalf("pick shop code=%d body=%s", rec.Code, rec.Body.String())
	}
	var picked struct {
		ShopID string `json:"shop_id"`
		Shop   struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			AddressLine string `json:"address_line"`
		} `json:"shop"`
	}
	decodeBody(t, rec.Body.Bytes(), &picked)
	if picked.ShopID != shops[0].ID || picked.Shop.ID != shops[0].ID || picked.Shop.Name == "" ||
		picked.Shop.AddressLine == "" {
		t.Fatalf("picked view = %+v, want shop readable", picked)
	}
	// Switching shops via PUT /v1/cart writes the new lines at the new shop.
	rec = doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"shop_id": shops[1].ID,
		"items":   []any{map[string]any{"product_id": pid, "qty": 1}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("switch+write code=%d body=%s", rec.Code, rec.Body.String())
	}
	var sw struct {
		ShopID string `json:"shop_id"`
		Items  []any  `json:"items"`
	}
	decodeBody(t, rec.Body.Bytes(), &sw)
	if sw.ShopID != shops[1].ID || len(sw.Items) != 1 {
		t.Fatalf("switch view = %+v", sw)
	}
	// Switching back with no items wipes (no carry-over).
	rec = doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{"shop_id": shops[0].ID})
	if rec.Code != http.StatusOK {
		t.Fatalf("switch-back code=%d body=%s", rec.Code, rec.Body.String())
	}
	decodeBody(t, rec.Body.Bytes(), &sw)
	if sw.ShopID != shops[0].ID || len(sw.Items) != 0 {
		t.Fatalf("switch must wipe lines, view = %+v", sw)
	}
	// Over-qty at the picked shop is rejected with the live count.
	rec = doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": 100}},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("over-qty code=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
	var conflict struct {
		Code      string `json:"code"`
		DeadLines []struct {
			ProductID string `json:"product_id"`
			Name      string `json:"name"`
			Want      int    `json:"want"`
			Have      int    `json:"have"`
		} `json:"dead_lines"`
	}
	decodeBody(t, rec.Body.Bytes(), &conflict)
	if conflict.Code != "stock_conflict" || len(conflict.DeadLines) != 1 {
		t.Fatalf("conflict = %+v", conflict)
	}
	if conflict.DeadLines[0].Have != s.Store.StockOf(pid, shops[0].ID) ||
		conflict.DeadLines[0].Want != 100 {
		t.Fatalf("dead line = %+v", conflict.DeadLines[0])
	}
}

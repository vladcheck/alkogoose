package gateway

import (
	"net/http"
	"testing"
)

// Ticket #11: sync endpoint revalidates against live stock; checkout drops
// out-of-stock lines and refuses an emptied cart.
func TestCheckoutSyncPreviewAndDrop(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	p1, p2 := firstTwoCatalogIDs(t, s)
	tokB, _ := registerToken(t, s, "syncB@x.t")
	tokD, _ := registerToken(t, s, "syncD@x.t")
	shop := pickShop(t, s, tokB)
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tokD,
		map[string]string{"shop_id": shop},
	); rec.Code != http.StatusOK {
		t.Fatalf("drainer pick code=%d", rec.Code)
	}
	// Clamp path on p1: B holds everything, D takes all but one.
	have1 := s.Store.StockOf(p1, shop)
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokB, map[string]any{
		"items": []any{map[string]any{"product_id": p1, "qty": have1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("B write code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokD, map[string]any{
		"items": []any{map[string]any{"product_id": p1, "qty": have1 - 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("D write code=%d body=%s", rec.Code, rec.Body.String())
	}
	oidD := createOrder(t, s, tokD)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidD+"/pay",
		tokD,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("D pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	sync := doReq(t, s, http.MethodPost, "/v1/cart/sync", tokB, nil)
	if sync.Code != http.StatusOK {
		t.Fatalf("sync code=%d body=%s", sync.Code, sync.Body.String())
	}
	var sv struct {
		ShopID string `json:"shop_id"`
		Before []struct {
			ProductID string `json:"product_id"`
			Qty       int    `json:"qty"`
		} `json:"before"`
		After []struct {
			ProductID string `json:"product_id"`
			Qty       int    `json:"qty"`
		} `json:"after"`
		Changes []struct {
			ProductID string `json:"product_id"`
			BeforeQty int    `json:"before_qty"`
			AfterQty  int    `json:"after_qty"`
		} `json:"changes"`
	}
	decodeBody(t, sync.Body.Bytes(), &sv)
	if sv.ShopID != shop || len(sv.Before) != 1 || sv.Before[0].Qty != have1 {
		t.Fatalf("sync before = %+v", sv)
	}
	if len(sv.After) != 1 || sv.After[0].Qty != 1 || len(sv.Changes) != 1 ||
		sv.Changes[0].BeforeQty != have1 || sv.Changes[0].AfterQty != 1 {
		t.Fatalf("sync after/changes = %+v / %+v, want clamp to 1", sv.After, sv.Changes)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders",
		tokB,
		map[string]string{"slot": ""},
	); rec.Code != http.StatusCreated {
		t.Fatalf("clamped checkout code=%d body=%s", rec.Code, rec.Body.String())
	}
	// Drop path on p2: B holds everything, D takes everything.
	tokB2, _ := registerToken(t, s, "syncB2@x.t")
	tokD2, _ := registerToken(t, s, "syncD2@x.t")
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tokB2,
		map[string]string{"shop_id": shop},
	); rec.Code != http.StatusOK {
		t.Fatalf("B2 pick code=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tokD2,
		map[string]string{"shop_id": shop},
	); rec.Code != http.StatusOK {
		t.Fatalf("D2 pick code=%d", rec.Code)
	}
	have2 := s.Store.StockOf(p2, shop)
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokB2, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": have2}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("B2 write code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokD2, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": have2}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("D2 write code=%d body=%s", rec.Code, rec.Body.String())
	}
	oidD2 := createOrder(t, s, tokD2)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidD2+"/pay",
		tokD2,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("D2 pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	sync2 := doReq(t, s, http.MethodPost, "/v1/cart/sync", tokB2, nil)
	var sv2 struct {
		After   []any `json:"after"`
		Changes []struct {
			ProductID string `json:"product_id"`
			BeforeQty int    `json:"before_qty"`
			AfterQty  int    `json:"after_qty"`
		} `json:"changes"`
	}
	decodeBody(t, sync2.Body.Bytes(), &sv2)
	if len(sv2.After) != 0 || len(sv2.Changes) != 1 || sv2.Changes[0].AfterQty != 0 {
		t.Fatalf("sync drop = %+v", sv2)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders",
		tokB2,
		map[string]string{"slot": ""},
	); rec.Code != 422 {
		t.Fatalf("emptied checkout code=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
}

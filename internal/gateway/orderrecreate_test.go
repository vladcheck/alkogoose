package gateway

import (
	"net/http"
	"testing"
)

// Ticket #12: one action rebuilding a fresh order from the current cart
// minus dead lines; the conflicted order stays unpayable, no charge for
// the failed attempt.
func TestOrderRecreateEndpoint(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	p1, p2 := firstTwoCatalogIDs(t, s)
	tokU, _ := registerToken(t, s, "recU@x.t")
	tokW, _ := registerToken(t, s, "recW@x.t")
	tokD, _ := registerToken(t, s, "recD@x.t")
	shop := pickShop(t, s, tokU)
	for _, tok := range []string{tokW, tokD} {
		if rec := doReq(
			t,
			s,
			http.MethodPut,
			"/v1/cart/shop",
			tok,
			map[string]string{"shop_id": shop},
		); rec.Code != http.StatusOK {
			t.Fatalf("pick code=%d", rec.Code)
		}
	}
	// Leave exactly one p2 unit, then U orders {p1:1, p2:1}.
	have2 := s.Store.StockOf(p2, shop)
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokD, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": have2 - 1}},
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
		t.Fatalf("D pay code=%d", rec.Code)
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokU, map[string]any{
		"items": []any{
			map[string]any{"product_id": p1, "qty": 1},
			map[string]any{"product_id": p2, "qty": 1},
		},
	}); rec.Code != http.StatusOK {
		t.Fatalf("U write code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders",
		tokU,
		map[string]string{"slot": "12:00–14:00"},
	)
	if rec.Code != http.StatusCreated {
		t.Fatalf("U create code=%d body=%s", rec.Code, rec.Body.String())
	}
	var o struct {
		ID string `json:"id"`
	}
	decodeBody(t, rec.Body.Bytes(), &o)
	// W takes the last p2 unit; U loses the race at payment.
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokW, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("W write code=%d body=%s", rec.Code, rec.Body.String())
	}
	oidW := createOrder(t, s, tokW)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidW+"/pay",
		tokW,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("W pay code=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+o.ID+"/pay",
		tokU,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusConflict {
		t.Fatalf("U pay code=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
	// One-tap recreate from the current cart minus the dead line.
	rec = doReq(t, s, http.MethodPost, "/v1/orders/"+o.ID+"/recreate", tokU, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("recreate code=%d body=%s", rec.Code, rec.Body.String())
	}
	var nu struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Items  []struct {
			ProductID string `json:"product_id"`
			Qty       int    `json:"qty"`
		} `json:"items"`
		Slot string `json:"slot"`
	}
	decodeBody(t, rec.Body.Bytes(), &nu)
	if nu.ID == o.ID || nu.Status != "created" {
		t.Fatalf("recreated = %+v", nu)
	}
	if len(nu.Items) != 1 || nu.Items[0].ProductID != p1 {
		t.Fatalf("recreated items = %+v, want only p1", nu.Items)
	}
	if nu.Slot != "12:00–14:00" {
		t.Fatalf("recreated slot = %q, want the pickup window kept", nu.Slot)
	}
	// The conflicted order stays unpayable; the failed attempt was not charged.
	get := doReq(t, s, http.MethodGet, "/v1/orders/"+o.ID, tokU, nil)
	var old struct {
		Status  string `json:"status"`
		Payment struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"payment"`
	}
	decodeBody(t, get.Body.Bytes(), &old)
	if old.Status != "unpayable" || old.Payment.Status != "pending" {
		t.Fatalf("conflicted = %+v, want unpayable + pending payment", old)
	}
	// The fresh order pays cleanly.
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+nu.ID+"/pay",
		tokU,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("fresh pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	// Only unpayable orders recreate; strangers get 404.
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+nu.ID+"/recreate",
		tokU,
		nil,
	); rec.Code != http.StatusConflict {
		t.Fatalf("recreate of paid order code=%d, want 409", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+o.ID+"/recreate",
		tokW,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("stranger recreate code=%d, want 404", rec.Code)
	}
}

// Finding 3: recreating after switching the cart to another shop is
// rejected with 409 shop_conflict naming both shops; re-picking the
// order's shop unblocks the recreate.
func TestOrderRecreateCrossShopConflict(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	p1, p2 := firstTwoCatalogIDs(t, s)
	tokU, _ := registerToken(t, s, "recshopU@x.t")
	tokW, _ := registerToken(t, s, "recshopW@x.t")
	shopA := pickShop(t, s, tokU)
	shops := s.Store.ListShops()
	if len(shops) < 2 {
		t.Fatalf("shops = %d, want >= 2", len(shops))
	}
	shopB := shops[1].ID
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tokW,
		map[string]string{"shop_id": shopA},
	); rec.Code != http.StatusOK {
		t.Fatalf("pick shop code=%d body=%s", rec.Code, rec.Body.String())
	}
	// Leave exactly one p2 unit, then U orders {p1:1, p2:1}.
	have2 := s.Store.StockOf(p2, shopA)
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokU, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": have2 - 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("setup write code=%d body=%s", rec.Code, rec.Body.String())
	}
	// Drain all but one p2 unit through U's own cart, then rewrite it to
	// {p1:1, p2:1} for the raced order.
	oidDrain := createOrder(t, s, tokU)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidDrain+"/pay",
		tokU,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("drain pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokU, map[string]any{
		"items": []any{
			map[string]any{"product_id": p1, "qty": 1},
			map[string]any{"product_id": p2, "qty": 1},
		},
	}); rec.Code != http.StatusOK {
		t.Fatalf("U write code=%d body=%s", rec.Code, rec.Body.String())
	}
	oidU := createOrder(t, s, tokU)
	// W takes the last p2 unit; U loses the race at payment.
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokW, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("W write code=%d body=%s", rec.Code, rec.Body.String())
	}
	oidW := createOrder(t, s, tokW)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidW+"/pay",
		tokW,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("W pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidU+"/pay",
		tokU,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusConflict {
		t.Fatalf("U pay code=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
	// U switches the cart to another shop, then recreates: 409 shop_conflict.
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tokU,
		map[string]string{"shop_id": shopB},
	); rec.Code != http.StatusOK {
		t.Fatalf("switch shop code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokU, map[string]any{
		"items": []any{map[string]any{"product_id": p1, "qty": 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("U rewrite code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec := doReq(t, s, http.MethodPost, "/v1/orders/"+oidU+"/recreate", tokU, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("cross-shop recreate code=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
	var shopConflict struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	decodeBody(t, rec.Body.Bytes(), &shopConflict)
	if shopConflict.Code != "shop_conflict" || shopConflict.Message == "" {
		t.Fatalf("recreate conflict = %+v, want shop_conflict naming the shops", shopConflict)
	}
	// Re-pick the order's shop and the recreate goes through.
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tokU,
		map[string]string{"shop_id": shopA},
	); rec.Code != http.StatusOK {
		t.Fatalf("re-pick code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokU, map[string]any{
		"items": []any{map[string]any{"product_id": p1, "qty": 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("U refill code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidU+"/recreate",
		tokU,
		nil,
	); rec.Code != http.StatusCreated {
		t.Fatalf("recreate at order shop code=%d body=%s, want 201", rec.Code, rec.Body.String())
	}
}

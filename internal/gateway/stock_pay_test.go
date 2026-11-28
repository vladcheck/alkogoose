package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
)

func stockOf(t *testing.T, s *Server, pid, shop string) int {
	t.Helper()
	return s.Store.StockOf(pid, shop)
}

func TestPayDecrementsStockExactly(t *testing.T) {
	s := newTestServer()
	tok, _ := registerToken(t, s, "stockok@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	o, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	if o.ShopID == "" {
		t.Fatal("order must carry a shop_id")
	}
	before := stockOf(t, s, pid, o.ShopID)
	if before < 1 {
		t.Fatalf("setup: stock = %d, want >= 1", before)
	}
	if rec := doReq(t, s, "POST", "/v1/orders/"+oid+"/pay", tok, map[string]string{"provider": "stub"}); rec.Code != http.StatusOK {
		t.Fatalf("pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := stockOf(t, s, pid, o.ShopID); got != before-1 {
		t.Fatalf("stock after pay = %d, want %d", got, before-1)
	}
	// Order view exposes the fulfilling shop.
	get := doReq(t, s, "GET", "/v1/orders/"+oid, tok, nil)
	var gv struct {
		ShopID string `json:"shop_id"`
	}
	if err := json.Unmarshal(get.Body.Bytes(), &gv); err != nil {
		t.Fatal(err)
	}
	if gv.ShopID != o.ShopID {
		t.Fatalf("view shop_id=%q, want %q", gv.ShopID, o.ShopID)
	}
}

func TestPayInsufficientStock409(t *testing.T) {
	s := newTestServer()
	tok, _ := registerToken(t, s, "stock409@x.t")
	pid := firstCatalogID(t, s)
	// More than any shop holds (seed rule caps at 12): creation succeeds,
	// payment must refuse with 409.
	rec := doReq(t, s, "PUT", "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": 100}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("cart code=%d body=%s", rec.Code, rec.Body.String())
	}
	oid := createOrder(t, s, tok)
	o, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	before := stockOf(t, s, pid, o.ShopID)
	payRec := doReq(t, s, "POST", "/v1/orders/"+oid+"/pay", tok, map[string]string{"provider": "stub"})
	if payRec.Code != http.StatusConflict {
		t.Fatalf("pay code=%d body=%s, want 409", payRec.Code, payRec.Body.String())
	}
	var conflict struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(payRec.Body.Bytes(), &conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.Code != "conflict" {
		t.Fatalf("code=%q, want conflict", conflict.Code)
	}
	// Payment stays pending, stock untouched, cart survives.
	pay, err := s.Store.PaymentByOrder(oid)
	if err != nil {
		t.Fatal(err)
	}
	if pay.Status != "pending" {
		t.Fatalf("payment status=%q, want pending", pay.Status)
	}
	if got := stockOf(t, s, pid, o.ShopID); got != before {
		t.Fatalf("stock changed on refused payment: %d -> %d", before, got)
	}
	got, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status == "paid" {
		t.Fatal("order must not be paid after 409")
	}
	cart := doReq(t, s, "GET", "/v1/cart", tok, nil)
	var cv struct {
		Items []any `json:"items"`
	}
	if err := json.Unmarshal(cart.Body.Bytes(), &cv); err != nil {
		t.Fatal(err)
	}
	if len(cv.Items) != 1 {
		t.Fatalf("cart must survive refused pay, body=%s", cart.Body.String())
	}
}

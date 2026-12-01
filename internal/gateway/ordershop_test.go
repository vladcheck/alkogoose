package gateway

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Ticket #8: order creation needs the picked shop; no auto-assign fallback.
func TestOrderCreateNeedsShop(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "noshop@x.t")
	pid := firstCatalogID(t, s)
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("shopless write code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": ""})
	if rec.Code != 422 {
		t.Fatalf("shopless create code=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	var out struct {
		Code string `json:"code"`
	}
	decodeBody(t, rec.Body.Bytes(), &out)
	if out.Code != "no_shop" {
		t.Fatalf("code=%q, want no_shop", out.Code)
	}
}

// Ticket #8 (webhook): the loser gets a stock-conflict naming the dead
// lines, acked 200 so the provider does not retry; the order is marked
// unpayable; no money moves.
func TestWebhookStockConflict(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tokA, _ := registerToken(t, s, "whA@x.t")
	tokB, _ := registerToken(t, s, "whB@x.t")
	pid := firstCatalogID(t, s)
	shop := pickShop(t, s, tokA)
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart/shop",
		tokB,
		map[string]string{"shop_id": shop},
	); rec.Code != http.StatusOK {
		t.Fatalf("pick code=%d", rec.Code)
	}
	have := s.Store.StockOf(pid, shop)
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokA, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": have}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("A write code=%d", rec.Code)
	}
	putCart(t, s, tokB, pid)
	oidA := createOrder(t, s, tokA)
	oidB := createOrder(t, s, tokB)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidA+"/pay",
		tokA,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("A pay code=%d", rec.Code)
	}
	// B's payment stays pending (stub pay would 409 first); drive the
	// provider webhook instead.
	payB, err := s.Store.CreatePayment(oidB, 1, "RUB", "stub")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"provider": "stub",
		"payload":  map[string]any{"payment_id": payB.ID, "order_id": oidB, "status": "succeeded"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("whsecret"))
	mac.Write(raw)
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(raw))
	req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	// The provider webhook is acked 200 carrying the stock_conflict body
	// (providers retry on 4xx/5xx); the order is still marked unpayable.
	if w.Code != http.StatusOK {
		t.Fatalf("webhook code=%d body=%s, want 200 ack", w.Code, w.Body.String())
	}
	var conflict struct {
		Code      string `json:"code"`
		Processed bool   `json:"processed"`
		PaymentID string `json:"payment_id"`
		DeadLines []struct {
			ProductID string `json:"product_id"`
			Name      string `json:"name"`
		} `json:"dead_lines"`
	}
	decodeBody(t, w.Body.Bytes(), &conflict)
	if conflict.Code != "stock_conflict" || len(conflict.DeadLines) != 1 ||
		conflict.DeadLines[0].ProductID != pid {
		t.Fatalf("webhook conflict = %+v", conflict)
	}
	if conflict.Processed || conflict.PaymentID != payB.ID {
		t.Fatalf("webhook ack = %+v, want processed=false for the conflicted payment", conflict)
	}
	got, err := s.Store.OrderByID(oidB)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "unpayable" {
		t.Fatalf("loser status = %q, want unpayable", got.Status)
	}
	if pay, _ := s.Store.PaymentByID(payB.ID); pay.Status != "pending" {
		t.Fatalf("loser payment = %q, want pending (no money moves)", pay.Status)
	}
	if left := s.Store.StockOf(pid, shop); left != 0 {
		t.Fatalf("stock = %d, want 0", left)
	}
}

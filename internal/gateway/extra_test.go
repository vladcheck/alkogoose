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

func TestWebhookSuccessMarksPaid(t *testing.T) {
	s := newTestServer()
	tok, _ := registerToken(t, s, "wh@x.t")
	list := doReq(t, s, "GET", "/v1/catalog", "", nil)
	var cat struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &cat)
	_ = doReq(t, s, "PUT", "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}},
	})
	ordRec := doReq(t, s, "POST", "/v1/orders", tok, map[string]string{"address_line": "A", "slot": "S"})
	var o struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(ordRec.Body.Bytes(), &o)
	pay, err := s.Store.PaymentByOrder(o.ID)
	if err != nil {
		// no payment yet (created without pay) — create via pay endpoint first
		payRec := doReq(t, s, "POST", "/v1/orders/"+o.ID+"/pay", tok, map[string]string{"provider": "stub"})
		var po struct {
			Payment struct {
				ID string `json:"id"`
			} `json:"payment"`
		}
		_ = json.Unmarshal(payRec.Body.Bytes(), &po)
		pay.ID = po.Payment.ID
		_ = pay
	}
	_ = err
	// reset order to payment_pending by creating a fresh order without paying
	tok2, _ := registerToken(t, s, "wh2@x.t")
	_ = doReq(t, s, "PUT", "/v1/cart", tok2, map[string]any{
		"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}},
	})
	ordRec2 := doReq(t, s, "POST", "/v1/orders", tok2, map[string]string{"address_line": "A", "slot": "S"})
	var o2 struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(ordRec2.Body.Bytes(), &o2)
	p2, _ := s.Store.CreatePayment(o2.ID, 100, "RUB", "stub")

	body, _ := json.Marshal(map[string]any{
		"provider":  "stub",
		"payload":   map[string]any{"payment_id": p2.ID, "order_id": o2.ID, "status": "succeeded"},
		"signature": "x",
	})
	mac := hmac.New(sha256.New, []byte("whsecret"))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))
	req := httptest.NewRequest("POST", "/v1/webhooks/payment", bytes.NewReader(body))
	req.Header.Set("X-Signature", sig)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	got, _ := s.Store.OrderByID(o2.ID)
	if got.Status != "paid" {
		t.Fatalf("status=%q", got.Status)
	}

	// Unknown payment → 400.
	body2, _ := json.Marshal(map[string]any{
		"provider":  "stub",
		"payload":   map[string]any{"payment_id": "nope", "status": "succeeded"},
		"signature": "x",
	})
	mac2 := hmac.New(sha256.New, []byte("whsecret"))
	mac2.Write(body2)
	req2 := httptest.NewRequest("POST", "/v1/webhooks/payment", bytes.NewReader(body2))
	req2.Header.Set("X-Signature", hex.EncodeToString(mac2.Sum(nil)))
	rec2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", rec2.Code)
	}
}

func TestErrorEnvelopeShape(t *testing.T) {
	s := newTestServer()
	rec := doReq(t, s, "GET", "/v1/me", "bogus-token", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code=%d", rec.Code)
	}
	var out map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out["code"] == "" || out["message"] == "" {
		t.Fatalf("bad envelope: %s", rec.Body.String())
	}
}

func TestCatalogQueryBranches(t *testing.T) {
	s := newTestServer()
	for _, q := range []string{
		"/v1/catalog?min_price=100&max_price=2000&min_abv=100&max_abv=5000&q=wine&page=1&page_size=5",
		"/v1/catalog?min_price=abc",
		"/v1/catalog?brand=B&page_size=200",
	} {
		rec := doReq(t, s, "GET", q, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", q, rec.Code, rec.Body.String())
		}
	}
	if rec := doReq(t, s, "GET", "/v1/catalog?page=0", "", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("page=0: code=%d", rec.Code)
	}
}

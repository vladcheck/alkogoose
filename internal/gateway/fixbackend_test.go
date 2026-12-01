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

	"github.com/vladcheck/alkogoose/internal/auth"
)

func TestSlotConflict409(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "slot1@x.t")
	pid := firstCatalogID(t, s)
	slot := "10:00–12:00"
	putCart(t, s, tok, pid)
	rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": slot})
	if rec.Code != http.StatusCreated {
		t.Fatalf("first create code=%d body=%s", rec.Code, rec.Body.String())
	}
	putCart(t, s, tok, pid)
	rec2 := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": slot})
	if rec2.Code != http.StatusConflict {
		t.Fatalf("second create code=%d body=%s", rec2.Code, rec2.Body.String())
	}
	var body map[string]any
	_ = json.Unmarshal(rec2.Body.Bytes(), &body)
	if body["code"] != "slot_busy" || body["suggested_slot"] != "12:00–14:00" {
		t.Fatalf("409 body=%s", rec2.Body.String())
	}
}

func TestCartSurvivesCreateClearedOnPay(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "cartpay@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": ""})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create code=%d body=%s", rec.Code, rec.Body.String())
	}
	var o struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &o)
	cart := doReq(t, s, http.MethodGet, "/v1/cart", tok, nil)
	var cv struct {
		Items []any `json:"items"`
	}
	_ = json.Unmarshal(cart.Body.Bytes(), &cv)
	if len(cv.Items) != 1 {
		t.Fatalf("cart must survive create, body=%s", cart.Body.String())
	}
	pay := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+o.ID+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	)
	if pay.Code != http.StatusOK {
		t.Fatalf("pay code=%d body=%s", pay.Code, pay.Body.String())
	}
	cart2 := doReq(t, s, http.MethodGet, "/v1/cart", tok, nil)
	var cv2 struct {
		Items []any `json:"items"`
	}
	_ = json.Unmarshal(cart2.Body.Bytes(), &cv2)
	if len(cv2.Items) != 0 {
		t.Fatalf("cart must be empty after pay, body=%s", cart2.Body.String())
	}
	pay2 := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+o.ID+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	)
	if pay2.Code != http.StatusOK {
		t.Fatalf("pay-twice code=%d body=%s", pay2.Code, pay2.Body.String())
	}
}

func TestWebhookFailedKeepsCart(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "whfail@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": ""})
	var o struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &o)
	payRec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+o.ID+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	)
	var po struct {
		Payment struct {
			ID string `json:"id"`
		} `json:"payment"`
	}
	_ = json.Unmarshal(payRec.Body.Bytes(), &po)
	_ = doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": 1}},
	})
	raw, err := json.Marshal(
		map[string]any{
			"provider": "stub",
			"payload": map[string]any{
				"payment_id": po.Payment.ID,
				"order_id":   o.ID,
				"status":     "failed",
			},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("whsecret"))
	mac.Write(raw)
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(raw))
	req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("webhook code=%d body=%s", w.Code, w.Body.String())
	}
	cart := doReq(t, s, http.MethodGet, "/v1/cart", tok, nil)
	var cv struct {
		Items []any `json:"items"`
	}
	_ = json.Unmarshal(cart.Body.Bytes(), &cv)
	if len(cv.Items) != 1 {
		t.Fatalf("failed pay must keep cart, body=%s", cart.Body.String())
	}
}

func TestDeleteMe(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, refresh := registerToken(t, s, "gone@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": ""})
	var o struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &o)
	u, _ := s.Store.UserByEmail("gone@x.t")
	_, _ = registerToken(t, s, "admkeep@x.t")
	admin, _ := s.Store.UserByEmail("admkeep@x.t")
	_, _ = s.Store.SetUserRole(admin.ID, auth.AdminRole)
	del := doReq(t, s, http.MethodDelete, "/v1/me", tok, nil)
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete code=%d body=%s", del.Code, del.Body.String())
	}
	if code := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/me",
		tok,
		nil,
	).Code; code != http.StatusUnauthorized {
		t.Fatalf("me-after-delete code=%d", code)
	}
	if code := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/auth/refresh",
		"",
		map[string]string{"refresh_token": refresh},
	).Code; code != http.StatusUnauthorized {
		t.Fatalf("refresh-after-delete code=%d", code)
	}
	if code := doReq(
		t,
		s,
		http.MethodDelete,
		"/v1/me",
		tok,
		nil,
	).Code; code != http.StatusUnauthorized {
		t.Fatalf("second delete code=%d", code)
	}
	got, err := s.Store.OrderByID(o.ID)
	if err != nil {
		t.Fatalf("order history lost: %v", err)
	}
	if got.UserID != u.ID {
		t.Fatalf("order user mismatch")
	}
}

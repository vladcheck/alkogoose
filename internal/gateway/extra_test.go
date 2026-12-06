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

func TestWebhookAfterCancellationDoesNotSettle(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "late-webhook@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	o, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	pay, err := s.Store.CreatePayment(oid, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Store.CancelOrder(o.UserID, oid)
	if err != nil {
		t.Fatal(err)
	}
	before := s.Store.StockOf(pid, o.ShopID)
	body, err := json.Marshal(map[string]any{
		"provider": "stub",
		"payload":  map[string]string{"payment_id": pay.ID, "status": "succeeded"},
	})
	if err != nil {
		t.Fatal(err)
	}
	mac := hmac.New(sha256.New, []byte("whsecret"))
	mac.Write(body)
	for range 2 {
		req := newReq(t, http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(body))
		req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		var ack struct {
			Processed bool `json:"processed"`
		}
		err = json.Unmarshal(rec.Body.Bytes(), &ack)
		if rec.Code != http.StatusOK || err != nil || ack.Processed {
			t.Fatalf("webhook response = %d %s", rec.Code, rec.Body.String())
		}
	}
	got, err := s.Store.OrderByID(oid)
	if err != nil || got.Status != "cancelled" {
		t.Fatalf("order = %+v, err = %v", got, err)
	}
	if got := s.Store.StockOf(pid, o.ShopID); got != before {
		t.Fatalf("stock = %d, want %d", got, before)
	}
}

func TestWebhookSuccessMarksPaid(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "wh@x.t")
	list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
	var cat struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &cat)
	pickShop(t, s, tok)
	_ = doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}},
	})
	ordRec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": "S"})
	var o struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(ordRec.Body.Bytes(), &o)
	pay, err := s.Store.PaymentByOrder(o.ID)
	if err != nil {
		// no payment yet (created without pay) — create via pay endpoint first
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
		pay.ID = po.Payment.ID
		_ = pay
	}
	_ = err
	// reset order to payment_pending by creating a fresh order without paying
	tok2, _ := registerToken(t, s, "wh2@x.t")
	pickShop(t, s, tok2)
	_ = doReq(t, s, http.MethodPut, "/v1/cart", tok2, map[string]any{
		"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}},
	})
	ordRec2 := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders",
		tok2,
		map[string]string{"slot": "12:00–14:00"},
	)
	var o2 struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(ordRec2.Body.Bytes(), &o2)
	p2, _ := s.Store.CreatePayment(o2.ID, 100, "RUB", "stub")

	body, err := json.Marshal(map[string]any{
		"provider":  "stub",
		"payload":   map[string]any{"payment_id": p2.ID, "order_id": o2.ID, "status": "succeeded"},
		"signature": "x",
	})
	if err != nil {
		t.Fatalf("Couldn't marshal: %q", err)
	}
	mac := hmac.New(sha256.New, []byte("whsecret"))
	mac.Write(body)
	sig := hex.EncodeToString(mac.Sum(nil))
	req := newReq(t, http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(body))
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
	body2, err := json.Marshal(map[string]any{
		"provider":  "stub",
		"payload":   map[string]any{"payment_id": "nope", "status": "succeeded"},
		"signature": "x",
	})
	if err != nil {
		t.Fatalf("Couldn't marshal: %q", err)
	}
	mac2 := hmac.New(sha256.New, []byte("whsecret"))
	mac2.Write(body2)
	req2 := newReq(t, http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(body2))
	req2.Header.Set("X-Signature", hex.EncodeToString(mac2.Sum(nil)))
	rec2 := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("code=%d", rec2.Code)
	}
}

func TestErrorEnvelopeShape(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	rec := doReq(t, s, http.MethodGet, "/v1/me", "bogus-token", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("code=%d", rec.Code)
	}
	var out map[string]string
	err := json.Unmarshal(rec.Body.Bytes(), &out)
	if err != nil {
		t.Fatal(err)
	}
	if out["code"] == "" || out["message"] == "" {
		t.Fatalf("bad envelope: %s", rec.Body.String())
	}
}

func TestCatalogQueryBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	for _, q := range []string{
		"/v1/catalog?min_price=100&max_price=2000&min_abv=100&max_abv=5000&q=wine&page=1&page_size=5",
		"/v1/catalog?min_price=abc",
		"/v1/catalog?brand=B&page_size=200",
	} {
		rec := doReq(t, s, http.MethodGet, q, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", q, rec.Code, rec.Body.String())
		}
	}
	if rec := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/catalog?page=0",
		"",
		nil,
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("page=0: code=%d", rec.Code)
	}
}

func TestNotFoundMethodNotAllowedJSON(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	rec := doReq(t, s, http.MethodGet, "/v1/nope", "", nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type=%q body=%s", ct, rec.Body.String())
	}
	var nf map[string]string
	err := json.Unmarshal(rec.Body.Bytes(), &nf)
	if err != nil {
		t.Fatal(err)
	}
	if nf["code"] != "not_found" {
		t.Fatalf("code=%q body=%s", nf["code"], rec.Body.String())
	}
	rec2 := doReq(t, s, http.MethodPost, "/v1/cart", "", nil)
	if rec2.Code != http.StatusMethodNotAllowed {
		t.Fatalf("code=%d body=%s", rec2.Code, rec2.Body.String())
	}
	if ct := rec2.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("content-type=%q body=%s", ct, rec2.Body.String())
	}
	var mna map[string]string
	err = json.Unmarshal(rec2.Body.Bytes(), &mna)
	if err != nil {
		t.Fatal(err)
	}
	if mna["code"] != "method_not_allowed" {
		t.Fatalf("code=%q body=%s", mna["code"], rec2.Body.String())
	}
}

func TestPublicUserPrivacyName(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "priv@x.t")
	me := doReq(t, s, http.MethodGet, "/v1/me", tok, nil)
	var agg struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	err := json.Unmarshal(me.Body.Bytes(), &agg)
	if err != nil {
		t.Fatal(err)
	}
	rec := doReq(t, s, http.MethodGet, "/v1/users/"+agg.User.ID, tok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var out map[string]any
	err = json.Unmarshal(rec.Body.Bytes(), &out)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := out["name"].(string)
	if name != "Test Buyer" {
		t.Fatalf("name=%q body=%s", name, rec.Body.String())
	}
	if _, ok := out["email"]; ok {
		t.Fatalf("email leaked: %s", rec.Body.String())
	}
	if bytes.Contains(rec.Body.Bytes(), []byte("@")) {
		t.Fatalf("body contains @: %s", rec.Body.String())
	}
}

func TestPaginationParity(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	registerToken(t, s, "adm1@x.t")
	au0, _ := s.Store.UserByEmail("adm1@x.t")
	au0, _ = s.Store.SetUserRole(au0.ID, auth.AdminRole)
	adminTok, err := s.Auth.SignAccess(au0.ID, []auth.UserRole{auth.AdminRole})
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"/v1/admin/users?page=0", "/v1/admin/products?page=0"} {
		if rec := doReq(t, s, http.MethodGet, q, adminTok, nil); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: code=%d body=%s", q, rec.Code, rec.Body.String())
		}
	}
	rec := doReq(t, s, http.MethodGet, "/v1/admin/users?page_size=100000", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	var au struct {
		Page struct {
			PageSize int `json:"page_size"`
		} `json:"page"`
	}
	err = json.Unmarshal(rec.Body.Bytes(), &au)
	if err != nil {
		t.Fatal(err)
	}
	if au.Page.PageSize != 100 {
		t.Fatalf("page_size=%d", au.Page.PageSize)
	}
	tok, _ := registerToken(t, s, "ord@x.t")
	list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
	var cat struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &cat)
	for range 3 {
		pickShop(t, s, tok)
		_ = doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
			"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}},
		})
		_ = doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": ""})
	}
	p1 := doReq(t, s, http.MethodGet, "/v1/orders?page=1&page_size=2", tok, nil)
	var o1 struct {
		Orders []any `json:"orders"`
		Page   struct {
			Total int `json:"total"`
		} `json:"page"`
	}
	err = json.Unmarshal(p1.Body.Bytes(), &o1)
	if err != nil {
		t.Fatal(err)
	}
	if len(o1.Orders) != 2 || o1.Page.Total != 3 {
		t.Fatalf("p1: n=%d total=%d body=%s", len(o1.Orders), o1.Page.Total, p1.Body.String())
	}
	p2 := doReq(t, s, http.MethodGet, "/v1/orders?page=2&page_size=2", tok, nil)
	var o2 struct {
		Orders []any `json:"orders"`
	}
	_ = json.Unmarshal(p2.Body.Bytes(), &o2)
	if len(o2.Orders) != 1 {
		t.Fatalf("p2: n=%d body=%s", len(o2.Orders), p2.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/orders?page=0",
		tok,
		nil,
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("orders page=0: code=%d", rec.Code)
	}
}

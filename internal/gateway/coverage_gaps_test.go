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

func mustAdminToken(t *testing.T, s *Server) string {
	t.Helper()
	_, refresh := registerToken(t, s, "covadmin@x.t")
	_ = refresh
	u, err := s.Store.UserByEmail("covadmin@x.t")
	if err != nil {
		t.Fatal(err)
	}
	u, err = s.Store.SetUserRole(u.ID, auth.AdminRole)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := s.Auth.SignAccess(u.ID, []auth.UserRole{auth.AdminRole})
	if err != nil {
		t.Fatal(err)
	}

	return tok
}

func firstCatalogID(t *testing.T, s *Server) string {
	t.Helper()
	list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
	if list.Code != http.StatusOK {
		t.Fatalf("catalog code=%d body=%s", list.Code, list.Body.String())
	}
	var cat struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	err := json.Unmarshal(list.Body.Bytes(), &cat)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Items) == 0 {
		t.Fatal("empty catalog")
	}

	return cat.Items[0].ID
}

func pickShop(t *testing.T, s *Server, tok string) string {
	t.Helper()
	shops := s.Store.ListShops()
	if len(shops) == 0 {
		s.Store.SeedShops()
		shops = s.Store.ListShops()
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

	return shops[0].ID
}

func putCart(t *testing.T, s *Server, tok, pid string) {
	t.Helper()
	pickShop(t, s, tok)
	rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": 1}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("cart code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func createOrder(t *testing.T, s *Server, tok string) string {
	t.Helper()
	rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": ""})
	if rec.Code != http.StatusCreated {
		t.Fatalf("order create code=%d body=%s", rec.Code, rec.Body.String())
	}
	var o struct {
		ID string `json:"id"`
	}
	err := json.Unmarshal(rec.Body.Bytes(), &o)
	if err != nil {
		t.Fatal(err)
	}

	return o.ID
}

func signWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)

	return hex.EncodeToString(mac.Sum(nil))
}

// Gap 1: order owned by another buyer is invisible to get/cancel/pay (404).
func TestCrossBuyerOrderForbidden(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	tokA, _ := registerToken(t, s, "ownera@x.t")
	tokB, _ := registerToken(t, s, "ownerb@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tokA, pid)
	oid := createOrder(t, s, tokA)

	for name, tc := range map[string]struct {
		method string
		path   string
		body   any
	}{
		"get":    {http.MethodGet, "/v1/orders/" + oid, nil},
		"cancel": {http.MethodPost, "/v1/orders/" + oid + "/cancel", nil},
		"pay":    {http.MethodPost, "/v1/orders/" + oid + "/pay", map[string]string{"provider": "stub"}},
	} {
		rec := doReq(t, s, tc.method, tc.path, tokB, tc.body)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s: code=%d body=%s", name, rec.Code, rec.Body.String())
		}
	}
}

// Gap 2: nonexistent user vs wrong password — both 401 with identical envelope.
func TestLoginFailuresIdenticalEnvelope(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	_, _ = registerToken(t, s, "same@x.t")
	mk := func(email, pw string) *httptest.ResponseRecorder {
		return doReq(
			t,
			s,
			http.MethodPost,
			"/v1/auth/login",
			"",
			map[string]string{"email": email, "password": pw},
		)
	}
	noUser := mk("nosuchuser@x.t", "secret123")
	wrongPw := mk("same@x.t", "wrongpass1")
	if noUser.Code != http.StatusUnauthorized || wrongPw.Code != http.StatusUnauthorized {
		t.Fatalf("codes: %d / %d", noUser.Code, wrongPw.Code)
	}
	var a, b map[string]string
	err := json.Unmarshal(noUser.Body.Bytes(), &a)
	if err != nil {
		t.Fatal(err)
	}
	err = json.Unmarshal(wrongPw.Body.Bytes(), &b)
	if err != nil {
		t.Fatal(err)
	}
	if a["code"] != b["code"] || a["message"] != b["message"] {
		t.Fatalf("envelopes differ: %v vs %v", a, b)
	}
	if a["code"] != "unauthorized" || a["message"] != "invalid credentials" {
		t.Fatalf("unexpected envelope: %v", a)
	}
}

// Gap 3: webhook happy path — signed payload marks payment succeeded + order paid.
func TestWebhookPaidOrderRoundTrip(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	tok, _ := registerToken(t, s, "whhappy@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	pay, err := s.Store.CreatePayment(oid, 100, "RUB", "stub")
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{
		"provider": "testpay",
		"payload":  map[string]any{"payment_id": pay.ID, "order_id": oid, "status": "succeeded"},
	})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(body))
	req.Header.Set("X-Signature", signWebhook("whsecret", body))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	got, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "paid" {
		t.Fatalf("order status=%q", got.Status)
	}
	p2, err := s.Store.PaymentByID(pay.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Status != "succeeded" {
		t.Fatalf("payment status=%q", p2.Status)
	}
}

// Gap 4a: double refund — first 200, second 400.
// Recorded current behavior: payment already refunded → 400 "only succeeded payments can be refunded".
func TestDoubleRefund(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	adminTok := mustAdminToken(t, s)
	tok, _ := registerToken(t, s, "dblref@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	if code := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	).Code; code != http.StatusOK {
		t.Fatalf("pay code=%d", code)
	}
	first := doReq(t, s, http.MethodPost, "/v1/admin/orders/"+oid+"/refund", adminTok, nil)
	if first.Code != http.StatusOK {
		t.Fatalf("first refund code=%d body=%s", first.Code, first.Body.String())
	}
	second := doReq(t, s, http.MethodPost, "/v1/admin/orders/"+oid+"/refund", adminTok, nil)
	if second.Code != http.StatusBadRequest {
		t.Fatalf("second refund code=%d body=%s", second.Code, second.Body.String())
	}
	var out map[string]string
	err := json.Unmarshal(second.Body.Bytes(), &out)
	if err != nil {
		t.Fatal(err)
	}
	if out["code"] != "bad_request" || out["message"] != "only succeeded payments can be refunded" {
		t.Fatalf("unexpected envelope: %v", out)
	}
}

// Gap 4b: cancel-after-pay — 409 conflict (already covered for paid; also paid→delivering→cancel).
// Recorded current behavior: paid and delivering orders cannot be cancelled → 409.
func TestCancelAfterPayConflict(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	adminTok := mustAdminToken(t, s)
	tok, _ := registerToken(t, s, "cxlpay@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	if code := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	).Code; code != http.StatusOK {
		t.Fatalf("pay code=%d", code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/cancel",
		tok,
		nil,
	); rec.Code != http.StatusConflict {
		t.Fatalf("cancel-after-pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/admin/orders/"+oid+"/status",
		adminTok,
		map[string]string{"status": "delivering"},
	); rec.Code != http.StatusOK {
		t.Fatalf("status code=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/cancel",
		tok,
		nil,
	); rec.Code != http.StatusConflict {
		t.Fatalf("cancel-delivering code=%d body=%s", rec.Code, rec.Body.String())
	}
}

// Gap 5: logout then refresh with same token → 401.
func TestLogoutThenRefreshUnauthorized(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	_, refresh := registerToken(t, s, "loref@x.t")
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/auth/logout",
		"",
		map[string]string{"refresh_token": refresh},
	); rec.Code != http.StatusNoContent {
		t.Fatalf("logout code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/auth/refresh",
		"",
		map[string]string{"refresh_token": refresh},
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("refresh code=%d body=%s", rec.Code, rec.Body.String())
	}
}

// Gap 6: vibe feedback → 202, persisted at store level (RecordFeedback round-trip).
func TestVibeFeedbackPersisted(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	tok, _ := registerToken(t, s, "fb@x.t")
	pid := firstCatalogID(t, s)
	rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations/req-1/feedback",
		tok,
		map[string]any{"product_id": pid, "rating": 5},
	)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	got := s.Store.Feedbacks()
	if len(got) != 1 {
		t.Fatalf("stored feedback count=%d", len(got))
	}
	if got[0].ProductID != pid || got[0].Rating != 5 || got[0].RequestID != "req-1" {
		t.Fatalf("stored feedback mismatch: %+v", got[0])
	}
	fb := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations/req-1/feedback",
		tok,
		map[string]any{"product_id": pid, "rating": 4},
	)
	if fb.Code != http.StatusAccepted {
		t.Fatalf("second feedback code=%d", fb.Code)
	}
	if n := len(s.Store.Feedbacks()); n != 2 {
		t.Fatalf("stored feedback count=%d", n)
	}
	bad := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations/req-1/feedback",
		tok,
		map[string]any{"product_id": pid, "rating": 9},
	)
	if bad.Code != http.StatusBadRequest {
		t.Fatalf("bad rating code=%d", bad.Code)
	}
	unknown := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations/req-1/feedback",
		tok,
		map[string]any{"product_id": "nope", "rating": 3},
	)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown product code=%d", unknown.Code)
	}
}

// Gap 7: admin product get/patch round-trip + admin user card.
func TestAdminProductGetPatchAndUserCard(t *testing.T) {
	t.Parallel()

	s := newTestServer()
	adminTok := mustAdminToken(t, s)
	buyerTok, _ := registerToken(t, s, "cardbuyer@x.t")
	created := doReq(t, s, http.MethodPost, "/v1/admin/products", adminTok, map[string]any{
		"sku": "COV-1", "name": "Cov Wine", "kind": "wine",
		"price": map[string]any{"amount_minor": 777, "currency": "RUB"},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create code=%d body=%s", created.Code, created.Body.String())
	}
	var p struct {
		ID string `json:"id"`
	}
	err := json.Unmarshal(created.Body.Bytes(), &p)
	if err != nil {
		t.Fatal(err)
	}
	got := doReq(t, s, http.MethodGet, "/v1/admin/products/"+p.ID, adminTok, nil)
	if got.Code != http.StatusOK {
		t.Fatalf("get code=%d body=%s", got.Code, got.Body.String())
	}
	var detail map[string]any
	err = json.Unmarshal(got.Body.Bytes(), &detail)
	if err != nil {
		t.Fatal(err)
	}
	if detail["sku"] != "COV-1" || detail["name"] != "Cov Wine" {
		t.Fatalf("detail mismatch: %v", detail)
	}
	patched := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/admin/products/"+p.ID,
		adminTok,
		map[string]any{"name": "Cov Wine v2", "in_stock": false},
	)
	if patched.Code != http.StatusOK {
		t.Fatalf("patch code=%d body=%s", patched.Code, patched.Body.String())
	}
	var after map[string]any
	err = json.Unmarshal(patched.Body.Bytes(), &after)
	if err != nil {
		t.Fatal(err)
	}
	if after["name"] != "Cov Wine v2" || after["in_stock"] != false {
		t.Fatalf("patch not applied: %v", after)
	}
	if rec := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/admin/products/no-such-id",
		adminTok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("missing product code=%d", rec.Code)
	}

	// admin user card
	buyer, err := s.Store.UserByEmail("cardbuyer@x.t")
	if err != nil {
		t.Fatal(err)
	}
	card := doReq(t, s, http.MethodGet, "/v1/admin/users/"+buyer.ID, adminTok, nil)
	if card.Code != http.StatusOK {
		t.Fatalf("user card code=%d body=%s", card.Code, card.Body.String())
	}
	var cardBody struct {
		User struct {
			ID    string          `json:"id"`
			Email string          `json:"email"`
			Roles []auth.UserRole `json:"roles"`
		} `json:"user"`
		Profile map[string]any `json:"profile"`
	}
	err = json.Unmarshal(card.Body.Bytes(), &cardBody)
	if err != nil {
		t.Fatal(err)
	}
	if cardBody.User.Email != "cardbuyer@x.t" || len(cardBody.User.Roles) != 1 ||
		cardBody.User.Roles[0] != auth.BuyerRole {
		t.Fatalf("card mismatch: %+v", cardBody.User)
	}
	if cardBody.Profile == nil {
		t.Fatal("missing profile in admin user card")
	}
	if rec := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/admin/users/no-such-id",
		adminTok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("missing user code=%d", rec.Code)
	}
	_ = buyerTok
}

// Gap 8: page_size=0 and negative on catalog/admin/orders.
// Recorded current behavior (no behavior change):
//   - /v1/catalog uses queryInt (no parsePage validation): page_size=0/-1 → 200
//     (store paginate defaults size<1 to 20; response echoes the raw page_size);
//     page=0/-1 → 400 "page must be >= 1".
//   - /v1/admin/* and /v1/orders use parsePage: page_size=0/negative or page=0/negative → 400.
func TestZeroNegativePagination(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	adminTok := mustAdminToken(t, s)
	tok, _ := registerToken(t, s, "page@x.t")
	for _, q := range []string{"/v1/catalog?page_size=0", "/v1/catalog?page_size=-1"} {
		if rec := doReq(t, s, http.MethodGet, q, tok, nil); rec.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", q, rec.Code, rec.Body.String())
		}
	}
	for _, q := range []string{
		"/v1/catalog?page=0", "/v1/catalog?page=-2",
		"/v1/admin/users?page_size=0", "/v1/admin/users?page_size=-3", "/v1/admin/users?page=0",
		"/v1/admin/products?page=0", "/v1/admin/products?page_size=-1",
		"/v1/orders?page_size=0", "/v1/orders?page_size=-2", "/v1/orders?page=-1",
	} {
		token := tok
		if len(q) >= 10 && q[:10] == "/v1/admin/" {
			token = adminTok
		}
		rec := doReq(t, s, http.MethodGet, q, token, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: code=%d body=%s", q, rec.Code, rec.Body.String())
		}
		var out map[string]string
		err := json.Unmarshal(rec.Body.Bytes(), &out)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		if out["code"] != "bad_request" {
			t.Fatalf("%s: envelope=%v", q, out)
		}
	}
}

// Validation3: refund amount bounds — negative → 400, oversize → 400, exact total → 200.
func TestRefundAmountValidation(t *testing.T) {
	t.Parallel()

	newPaidOrder := func(t *testing.T) (*Server, string, string) {
		t.Helper()
		s := newTestServer()
		adminTok := mustAdminToken(t, s)
		tok, _ := registerToken(t, s, "refamt@x.t")
		pid := firstCatalogID(t, s)
		putCart(t, s, tok, pid)
		oid := createOrder(t, s, tok)
		if code := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/orders/"+oid+"/pay",
			tok,
			map[string]string{"provider": "stub"},
		).Code; code != http.StatusOK {
			t.Fatalf("pay code=%d", code)
		}

		return s, adminTok, oid
	}
	paymentTotal := func(t *testing.T, s *Server, oid string) int64 {
		t.Helper()
		pay, err := s.Store.PaymentByOrder(oid)
		if err != nil {
			t.Fatal(err)
		}

		return pay.AmountMinor
	}
	t.Run("negative 400", func(t *testing.T) {
		t.Parallel()
		s, adminTok, oid := newPaidOrder(t)
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/admin/orders/"+oid+"/refund",
			adminTok,
			map[string]any{"amount_minor": -100},
		)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("oversize 400", func(t *testing.T) {
		t.Parallel()
		s, adminTok, oid := newPaidOrder(t)
		total := paymentTotal(t, s, oid)
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/admin/orders/"+oid+"/refund",
			adminTok,
			map[string]any{"amount_minor": total + 1},
		)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("exact total 200 refunded", func(t *testing.T) {
		t.Parallel()
		s, adminTok, oid := newPaidOrder(t)
		total := paymentTotal(t, s, oid)
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/admin/orders/"+oid+"/refund",
			adminTok,
			map[string]any{"amount_minor": total},
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		err := json.Unmarshal(rec.Body.Bytes(), &out)
		if err != nil {
			t.Fatal(err)
		}
		if out["status"] != "refunded" {
			t.Fatalf("status=%v body=%s", out["status"], rec.Body.String())
		}
	})
	t.Run("absent 200 refunded", func(t *testing.T) {
		t.Parallel()
		s, adminTok, oid := newPaidOrder(t)
		rec := doReq(t, s, http.MethodPost, "/v1/admin/orders/"+oid+"/refund", adminTok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		err := json.Unmarshal(rec.Body.Bytes(), &out)
		if err != nil {
			t.Fatal(err)
		}
		if out["status"] != "refunded" {
			t.Fatalf("status=%v body=%s", out["status"], rec.Body.String())
		}
	})
	t.Run("partial 200 partially_refunded", func(t *testing.T) {
		t.Parallel()
		s, adminTok, oid := newPaidOrder(t)
		total := paymentTotal(t, s, oid)
		if total < 2 {
			t.Skip("total too small for partial refund")
		}
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/admin/orders/"+oid+"/refund",
			adminTok,
			map[string]any{"amount_minor": total - 1},
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		err := json.Unmarshal(rec.Body.Bytes(), &out)
		if err != nil {
			t.Fatal(err)
		}
		if out["status"] != "partially_refunded" {
			t.Fatalf("status=%v body=%s", out["status"], rec.Body.String())
		}
		if rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/admin/orders/"+oid+"/refund",
			adminTok,
			nil,
		); rec.Code != http.StatusBadRequest {
			t.Fatalf("second refund code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

// Validation3: upload size bound (5 MiB → 413) + image allowlist (text/plain → 400, 1-byte png → 201).
func TestUploadValidation(t *testing.T) {
	t.Parallel()
	newServer := func(t *testing.T) (*Server, string) {
		t.Helper()
		s := newTestServer()
		tok, _ := registerToken(t, s, "upval@x.t")

		return s, tok
	}
	t.Run("oversize 413", func(t *testing.T) {
		t.Parallel()
		s, tok := newServer(t)
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/uploads",
			tok,
			map[string]any{
				"filename":     "big.jpg",
				"content_type": "image/jpeg",
				"size_bytes":   11 << 20,
			},
		)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("text plain 400", func(t *testing.T) {
		t.Parallel()
		s, tok := newServer(t)
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/uploads",
			tok,
			map[string]any{"filename": "a.txt", "content_type": "text/plain", "size_bytes": 10},
		)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("tiny png 201", func(t *testing.T) {
		t.Parallel()
		s, tok := newServer(t)
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/uploads",
			tok,
			map[string]any{"filename": "a.png", "content_type": "image/png", "size_bytes": 1},
		)
		if rec.Code != http.StatusCreated {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
}

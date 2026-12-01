package gateway

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
)

func mustAdmin(t *testing.T, s *Server) string {
	t.Helper()

	return mustAdminToken(t, s)
}

// Error/edge branches across handlers: all real requests through Server.
func TestAuthErrorBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	post := func(path, token string, body any) int {
		return doReq(t, s, http.MethodPost, path, token, body).Code
	}
	if c := post(
		"/v1/auth/register",
		"",
		map[string]string{"email": "nope", "password": "secret123"},
	); c != http.StatusBadRequest {
		t.Fatalf("bad email code=%d", c)
	}
	if c := post(
		"/v1/auth/register",
		"",
		map[string]string{"email": "a@b.c", "password": "short"},
	); c != http.StatusBadRequest {
		t.Fatalf("short pw code=%d", c)
	}
	if c := post(
		"/v1/auth/login",
		"",
		map[string]string{"email": "nobody@x.t", "password": "whatever1"},
	); c != http.StatusUnauthorized {
		t.Fatalf("login unknown code=%d", c)
	}
	if c := post("/v1/auth/refresh", "", map[string]any{}); c != http.StatusUnauthorized {
		t.Fatalf("refresh empty code=%d", c)
	}
	if c := post(
		"/v1/auth/refresh",
		"",
		map[string]string{"refresh_token": "garbage"},
	); c != http.StatusUnauthorized {
		t.Fatalf("refresh garbage code=%d", c)
	}
	if c := post("/v1/auth/logout", "", map[string]any{}); c != http.StatusUnauthorized {
		t.Fatalf("logout empty code=%d", c)
	}
	if c := post(
		"/v1/auth/logout",
		"",
		map[string]string{"refresh_token": "nope"},
	); c != http.StatusUnauthorized {
		t.Fatalf("logout unknown code=%d", c)
	}
}

func TestCartErrorBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "carterr@x.t")
	if rec := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/cart",
		"bogus",
		nil,
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cart get unauth=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodDelete,
		"/v1/cart",
		"bogus",
		nil,
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("cart clear unauth=%d", rec.Code)
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": "nope", "qty": 1}},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown product=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": "x", "qty": 0}},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("qty 0=%d", rec.Code)
	}
	// empty items clears the cart → 200 with empty items
	if rec := doReq(
		t,
		s,
		http.MethodPut,
		"/v1/cart",
		tok,
		map[string]any{"items": []any{}},
	); rec.Code != http.StatusOK {
		t.Fatalf("empty items=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestOrderPayBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "paybr@x.t")
	if rec := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/orders/nope",
		tok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("get unknown=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/nope/cancel",
		tok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("cancel unknown=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/nope/pay",
		tok,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusNotFound {
		t.Fatalf("pay unknown=%d", rec.Code)
	}
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	// unpaid order exposes pending payment stub
	get := doReq(t, s, http.MethodGet, "/v1/orders/"+oid, tok, nil)
	var gv struct {
		Payment map[string]any `json:"payment"`
	}
	err := json.Unmarshal(get.Body.Bytes(), &gv)
	if err != nil {
		t.Fatal(err)
	}
	if gv.Payment["status"] != "pending" {
		t.Fatalf("payment=%v", gv.Payment)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/pay",
		tok,
		map[string]any{},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("pay no provider=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("pay=%d", rec.Code)
	}
	// second pay is idempotent → 200 again (CreatePayment returns existing payment)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("repay=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestAdminErrorBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	adminTok := mustAdmin(t, s)
	tok, _ := registerToken(t, s, "admerr@x.t")
	u, _ := s.Store.UserByEmail("admerr@x.t")
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/admin/users/"+u.ID+"/roles",
		adminTok,
		map[string]string{"role": "super"},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad role=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/admin/users/nope/roles",
		adminTok,
		map[string]auth.UserRole{"role": auth.AdminRole},
	); rec.Code != http.StatusNotFound {
		t.Fatalf("role unknown user=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/admin/products",
		adminTok,
		map[string]string{"name": "x"},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("product missing fields=%d", rec.Code)
	}
	dup := doReq(t, s, http.MethodPost, "/v1/admin/products", adminTok, map[string]any{
		"sku":   "DUP-1",
		"name":  "D",
		"kind":  "wine",
		"price": map[string]any{"amount_minor": 1, "currency": "RUB"},
	})
	if dup.Code != http.StatusCreated {
		t.Fatalf("create=%d", dup.Code)
	}
	if rec := doReq(t, s, http.MethodPost, "/v1/admin/products", adminTok, map[string]any{
		"sku":   "DUP-1",
		"name":  "D2",
		"kind":  "wine",
		"price": map[string]any{"amount_minor": 1, "currency": "RUB"},
	}); rec.Code != http.StatusBadRequest {
		t.Fatalf("dup sku=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/admin/products/nope",
		adminTok,
		map[string]string{"name": "x"},
	); rec.Code != http.StatusNotFound {
		t.Fatalf("patch unknown=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/admin/orders/nope/status",
		adminTok,
		map[string]string{"status": "paid"},
	); rec.Code != http.StatusNotFound {
		t.Fatalf("status unknown order=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/admin/orders/nope/status",
		adminTok,
		map[string]any{},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("status empty=%d", rec.Code)
	}
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	if rec := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/admin/orders/"+oid+"/status",
		adminTok,
		map[string]string{"status": "weird"},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("status weird=%d", rec.Code)
	}
	// refund with no payment yet → 400; refund unknown order → 404
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/admin/orders/"+oid+"/refund",
		adminTok,
		nil,
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("refund unpaid=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/admin/orders/nope/refund",
		adminTok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("refund unknown=%d", rec.Code)
	}
	_ = u
}

func TestUploadMeVibeBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "umv@x.t")
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/uploads",
		"bogus",
		nil,
	); rec.Code != http.StatusUnauthorized {
		t.Fatalf("upload unauth=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/uploads",
		tok,
		map[string]any{"filename": "a.png"},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("upload bad body=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodDelete,
		"/v1/uploads/nope",
		tok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("upload del unknown=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/uploads/nope/confirm",
		tok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("upload confirm unknown=%d", rec.Code)
	}
	up := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/uploads",
		tok,
		map[string]any{"filename": "a.png", "content_type": "image/png", "size_bytes": 10},
	)
	if up.Code != http.StatusCreated {
		t.Fatalf("upload create=%d", up.Code)
	}
	var uv struct {
		UploadID string `json:"upload_id"`
	}
	err := json.Unmarshal(up.Body.Bytes(), &uv)
	if err != nil {
		t.Fatal(err)
	}
	putReq := httptest.NewRequest(
		http.MethodPut,
		"/v1/uploads/"+uv.UploadID+"/blob",
		bytes.NewReader([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}),
	)
	putReq.Header.Set("Content-Type", "image/png")
	putReq.Header.Set("Authorization", "Bearer "+tok)
	putRec := httptest.NewRecorder()
	s.Handler().ServeHTTP(putRec, putReq)
	if putRec.Code != http.StatusOK {
		t.Fatalf("put=%d body=%s", putRec.Code, putRec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/uploads/"+uv.UploadID+"/confirm",
		tok,
		nil,
	); rec.Code != http.StatusOK {
		t.Fatalf("confirm=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodDelete,
		"/v1/uploads/"+uv.UploadID,
		tok,
		nil,
	); rec.Code != http.StatusNoContent {
		t.Fatalf("delete=%d", rec.Code)
	}

	if rec := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/me",
		tok,
		map[string]any{"avatar_media_id": uv.UploadID},
	); rec.Code != http.StatusOK {
		t.Fatalf("me patch avatar=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/me/addresses",
		tok,
		map[string]string{"label": "", "line": ""},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("addr bad=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodDelete,
		"/v1/me/addresses/nope",
		tok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("addr del unknown=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/users/nope",
		tok,
		nil,
	); rec.Code != http.StatusNotFound {
		t.Fatalf("public user unknown=%d", rec.Code)
	}
	// named public user (FullName set) exercises the name branch
	patch := doReq(
		t,
		s,
		http.MethodPatch,
		"/v1/me",
		tok,
		map[string]string{"full_name": "Test User"},
	)
	if patch.Code != http.StatusOK {
		t.Fatalf("me patch=%d", patch.Code)
	}
	me, _ := s.Store.UserByEmail("umv@x.t")
	if rec := doReq(t, s, http.MethodGet, "/v1/users/"+me.ID, tok, nil); rec.Code != http.StatusOK {
		t.Fatalf("public user=%d", rec.Code)
	} else if !strings.Contains(rec.Body.String(), "Test User") {
		t.Fatalf("public name not exposed: %s", rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations",
		"",
		map[string]string{"vibe_text": ""},
	); rec.Code != http.StatusBadRequest {
		t.Fatalf("vibe empty=%d", rec.Code)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations",
		"",
		map[string]any{"vibe_text": "dry red", "limit": 1000},
	); rec.Code != http.StatusOK {
		t.Fatalf("vibe big limit=%d", rec.Code)
	}
	// user with empty role → roleOf defaults to buyer
	_, _ = registerToken(t, s, "norole@x.t")
	nr, _ := s.Store.UserByEmail("norole@x.t")
	_, _ = s.Store.SetUserRole(nr.ID, auth.BuyerRole)
	nrTok, err := s.Auth.SignAccess(nr.ID, []auth.UserRole{auth.BuyerRole})
	if err != nil {
		t.Fatal(err)
	}
	if rec := doReq(t, s, http.MethodGet, "/v1/me", nrTok, nil); rec.Code != http.StatusOK {
		t.Fatalf("me=%d", rec.Code)
	} else if !strings.Contains(rec.Body.String(), `"roles":[0]`) {
		t.Fatalf("default role missing: %s", rec.Body.String())
	}
}

func TestCatalogFilterBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	adminTok := mustAdmin(t, s)
	// product without brand exercises toCard-no-brand; with photos exercises photo_url
	rec := doReq(t, s, http.MethodPost, "/v1/admin/products", adminTok, map[string]any{
		"sku": "NOBRAND-1", "name": "Mystery Drink", "kind": "spirits",
		"price":           map[string]any{"amount_minor": 500, "currency": "RUB"},
		"photo_media_ids": []string{"m1"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create=%d body=%s", rec.Code, rec.Body.String())
	}
	for _, q := range []string{
		"/v1/catalog?kind=wine", "/v1/catalog?brand=B", "/v1/catalog?q=dry",
		"/v1/catalog?min_price=100&max_price=2000", "/v1/catalog?min_price=bogus",
		"/v1/catalog?min_abv=5&max_abv=50", "/v1/catalog?page_size=100000",
	} {
		if r := doReq(t, s, http.MethodGet, q, "", nil); r.Code != http.StatusOK {
			t.Fatalf("%s: code=%d body=%s", q, r.Code, r.Body.String())
		}
	}
	if r := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/catalog?page_size=100000",
		"",
		nil,
	); r.Code != http.StatusOK {
		t.Fatalf("clamp=%d", r.Code)
	} else {
		var out struct {
			Page struct {
				PageSize int `json:"page_size"`
			} `json:"page"`
		}
		err := json.Unmarshal(r.Body.Bytes(), &out)
		if err != nil {
			t.Fatal(err)
		}
		if out.Page.PageSize != 100 {
			t.Fatalf("page_size=%d", out.Page.PageSize)
		}
	}
	if r := doReq(
		t,
		s,
		http.MethodGet,
		"/v1/catalog/nope",
		"",
		nil,
	); r.Code != http.StatusNotFound {
		t.Fatalf("catalog get unknown=%d", r.Code)
	}
}

func TestWebhookErrorBranches(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	send := func(raw []byte, withSig bool) (int, string) {
		req := httptest.NewRequest(http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(raw))
		if withSig {
			req.Header.Set("X-Signature", signWebhook("whsecret", raw))
		}
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)

		return rec.Code, rec.Body.String()
	}
	cases := []struct {
		name string
		body string
		sign bool
		want int
	}{
		{"bad json", "{bad", true, http.StatusBadRequest},
		{"missing provider", `{"payload":{"payment_id":"x"}}`, true, http.StatusBadRequest},
		{
			"missing payment id",
			`{"provider":"p","payload":{"status":"succeeded"}}`,
			true,
			http.StatusBadRequest,
		},
		{"no signature", `{"provider":"p"}`, false, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		if code, body := send([]byte(tc.body), tc.sign); code != tc.want {
			t.Fatalf("%s: code=%d body=%s", tc.name, code, body)
		}
	}
}

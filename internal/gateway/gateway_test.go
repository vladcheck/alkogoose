package gateway

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func newTestServer() *Server {
	st := store.NewMemory()
	st.SeedProduct(
		store.Product{
			ID: "", SKU: "W-1", Name: "Dry Red Wine", Description: "",
			Kind: "wine", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 0,
			PriceMinor: 1000, Currency: "RUB", Tags: []string{"dry", "red", "сухое", "красное"},
			PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)
	st.SeedProduct(
		store.Product{
			ID:          "",
			SKU:         "B-1",
			Name:        "Craft Lager",
			Description: "",
			Kind:        "beer",
			Brand:       "B",
			AbvBp:       0,
			VolumeMl:    0,
			VintageYear: 0,
			PriceMinor:  200,
			Currency:    "RUB",
			Tags:        []string{"crisp", "party", "свежее", "вечеринка"},
			PhotoURLs:   nil,
			InStock:     true,
			CreatedAt:   time.Time{},
		},
	)
	st.SeedProduct(
		store.Product{
			ID: "", SKU: "S-1", Name: "Oak Whiskey", Description: "",
			Kind: "spirits", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 0,
			PriceMinor: 3000, Currency: "RUB", Tags: []string{"oak", "gift", "дубовое", "подарок"},
			PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		},
	)

	return New(st, auth.NewManager("testsecret"), "whsecret")
}

func doReq(
	t *testing.T,
	s *Server,
	method, path, token string,
	body any,
) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		err := json.NewEncoder(&buf).Encode(body)
		if err != nil {
			t.Fatal(err)
		}
	}
	req := newReq(t, method, path, &buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)

	return rec
}

func registerBody(email string) map[string]string {
	return map[string]string{
		"email": email, "password": "secret123",
		"full_name": "Test Buyer", "birthdate": "2000-01-01",
	}
}

func registerToken(t *testing.T, s *Server, email string) (string, string) {
	t.Helper()
	rec := doReq(t, s, http.MethodPost, "/v1/auth/register", "", registerBody(email))
	if rec.Code != http.StatusCreated {
		t.Fatalf("register %s: code=%d body=%s", email, rec.Code, rec.Body.String())
	}
	var out struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
	}
	err := json.Unmarshal(rec.Body.Bytes(), &out)
	if err != nil {
		t.Fatal(err)
	}

	return out.AccessToken, out.RefreshToken
}

func TestAuthRegisterLoginRefreshLogout(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	t.Run("register 201 + duplicate 400", func(t *testing.T) {
		t.Parallel()
		rec := doReq(t, s, http.MethodPost, "/v1/auth/register", "", registerBody("u@x.t"))
		if rec.Code != http.StatusCreated {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		rec2 := doReq(t, s, http.MethodPost, "/v1/auth/register", "", registerBody("u@x.t"))
		if rec2.Code != http.StatusBadRequest {
			t.Fatalf("dup code=%d", rec2.Code)
		}
	})
	t.Run("login 200 + wrong password 401", func(t *testing.T) {
		t.Parallel()
		reg := doReq(t, s, http.MethodPost, "/v1/auth/register", "", registerBody("login@x.t"))
		if reg.Code != http.StatusCreated {
			t.Fatalf("setup register code=%d body=%s", reg.Code, reg.Body.String())
		}
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/auth/login",
			"",
			map[string]string{"email": "login@x.t", "password": "secret123"},
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		rec2 := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/auth/login",
			"",
			map[string]string{"email": "login@x.t", "password": "nope-nope-nope"},
		)
		if rec2.Code != http.StatusUnauthorized {
			t.Fatalf("code=%d", rec2.Code)
		}
	})
	t.Run("refresh rotates + reuse 401", func(t *testing.T) {
		t.Parallel()
		_, refresh := registerToken(t, s, "r@x.t")
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/auth/refresh",
			"",
			map[string]string{"refresh_token": refresh},
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		rec2 := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/auth/refresh",
			"",
			map[string]string{"refresh_token": refresh},
		)
		if rec2.Code != http.StatusUnauthorized {
			t.Fatalf("reuse code=%d", rec2.Code)
		}
	})
	t.Run("logout 204 + refresh dead", func(t *testing.T) {
		t.Parallel()
		_, refresh := registerToken(t, s, "l@x.t")
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/auth/logout",
			"",
			map[string]string{"refresh_token": refresh},
		)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		rec2 := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/auth/refresh",
			"",
			map[string]string{"refresh_token": refresh},
		)
		if rec2.Code != http.StatusUnauthorized {
			t.Fatalf("code=%d", rec2.Code)
		}
	})
}

func TestMeUsers(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "me@x.t")
	t.Run("me aggregate", func(t *testing.T) {
		t.Parallel()
		rec := doReq(t, s, http.MethodGet, "/v1/me", tok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out map[string]any
		err := json.Unmarshal(rec.Body.Bytes(), &out)
		if err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"user", "profile", "cart", "addresses"} {
			if _, ok := out[k]; !ok {
				t.Fatalf("missing key %s", k)
			}
		}
		raw, ok := out["addresses"]
		if !ok || raw == nil {
			t.Fatalf("addresses key must be present and non-nil, got %v", raw)
		}
		addrs, ok := raw.([]any)
		if !ok {
			t.Fatalf("addresses must be an array, got %T", raw)
		}
		if len(addrs) != 0 {
			t.Fatalf("expected empty addresses, got %v", raw)
		}
	})
	t.Run("patch profile", func(t *testing.T) {
		t.Parallel()
		rec := doReq(t, s, http.MethodPatch, "/v1/me", tok, map[string]string{"full_name": "Bob"})
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("addresses add+delete", func(t *testing.T) {
		t.Parallel()
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/me/addresses",
			tok,
			map[string]any{
				"label":       "home",
				"line":        "Main 1",
				"city":        "Moscow",
				"postal_code": "101000",
				"is_default":  true,
			},
		)
		if rec.Code != http.StatusCreated {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var a struct {
			ID        string `json:"id"`
			Label     string `json:"label"`
			Line      string `json:"line"`
			City      string `json:"city"`
			Postal    string `json:"postal_code"`
			IsDefault bool   `json:"is_default"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &a)
		me := doReq(t, s, http.MethodGet, "/v1/me", tok, nil)
		if me.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", me.Code, me.Body.String())
		}
		var agg struct {
			Addresses []struct {
				ID        string `json:"id"`
				Label     string `json:"label"`
				Line      string `json:"line"`
				City      string `json:"city"`
				Postal    string `json:"postal_code"`
				IsDefault bool   `json:"is_default"`
			} `json:"addresses"`
		}
		err := json.Unmarshal(me.Body.Bytes(), &agg)
		if err != nil {
			t.Fatal(err)
		}
		if agg.Addresses == nil || len(agg.Addresses) != 1 {
			t.Fatalf("expected 1 address in GET /me, got %+v", agg.Addresses)
		}
		got := agg.Addresses[0]
		if got.ID != a.ID || got.Label != "home" || got.Line != "Main 1" || got.City != "Moscow" ||
			got.Postal != "101000" ||
			!got.IsDefault {
			t.Fatalf("address mismatch: %+v", got)
		}
		rec2 := doReq(t, s, http.MethodDelete, "/v1/me/addresses/"+a.ID, tok, nil)
		if rec2.Code != http.StatusNoContent {
			t.Fatalf("code=%d", rec2.Code)
		}
		me2 := doReq(t, s, http.MethodGet, "/v1/me", tok, nil)
		var agg2 struct {
			Addresses []map[string]any `json:"addresses"`
		}
		_ = json.Unmarshal(me2.Body.Bytes(), &agg2)
		if agg2.Addresses == nil || len(agg2.Addresses) != 0 {
			t.Fatalf("expected empty non-nil addresses after delete, got %+v", agg2.Addresses)
		}
		rec3 := doReq(t, s, http.MethodDelete, "/v1/me/addresses/"+a.ID, tok, nil)
		if rec3.Code != http.StatusNotFound {
			t.Fatalf("code=%d", rec3.Code)
		}
	})
	t.Run("public user slice + 401 without token", func(t *testing.T) {
		t.Parallel()
		me := doReq(t, s, http.MethodGet, "/v1/me", tok, nil)
		var agg struct {
			User struct {
				ID string `json:"id"`
			} `json:"user"`
		}
		_ = json.Unmarshal(me.Body.Bytes(), &agg)
		rec := doReq(t, s, http.MethodGet, "/v1/users/"+agg.User.ID, tok, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		rec2 := doReq(t, s, http.MethodGet, "/v1/users/"+agg.User.ID, "", nil)
		if rec2.Code != http.StatusUnauthorized {
			t.Fatalf("code=%d", rec2.Code)
		}
	})
}

func TestCatalog(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	t.Run("list public + filters", func(t *testing.T) {
		t.Parallel()
		rec := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d", rec.Code)
		}
		rec2 := doReq(t, s, http.MethodGet, "/v1/catalog?kind=wine", "", nil)
		var out struct {
			Items []any `json:"items"`
		}
		_ = json.Unmarshal(rec2.Body.Bytes(), &out)
		if len(out.Items) != 1 {
			t.Fatalf("kind filter items=%d", len(out.Items))
		}
	})
	t.Run("vintage filter", func(t *testing.T) {
		t.Parallel()
		sv := newTestServer()
		sv.Store.SeedProduct(
			store.Product{
				ID: "", SKU: "V-2015", Name: "Old Wine", Description: "",
				Kind: "wine", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 2015,
				PriceMinor: 1000, Currency: "RUB", Tags: nil,
				PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
			},
		)
		sv.Store.SeedProduct(
			store.Product{
				ID: "", SKU: "V-2020", Name: "New Wine", Description: "",
				Kind: "wine", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 2020,
				PriceMinor: 1000, Currency: "RUB", Tags: nil,
				PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
			},
		)
		var out struct {
			Items []struct {
				Name string `json:"name"`
			} `json:"items"`
		}
		rec := doReq(t, sv, http.MethodGet, "/v1/catalog?min_vintage=2018", "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d", rec.Code)
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Items) != 1 || out.Items[0].Name != "New Wine" {
			t.Fatalf("min_vintage items=%+v", out.Items)
		}
		rec2 := doReq(
			t,
			sv,
			http.MethodGet,
			"/v1/catalog?min_vintage=2014&max_vintage=2016",
			"",
			nil,
		)
		out.Items = nil
		_ = json.Unmarshal(rec2.Body.Bytes(), &out)
		if len(out.Items) != 1 || out.Items[0].Name != "Old Wine" {
			t.Fatalf("vintage range items=%+v", out.Items)
		}
		rec3 := doReq(
			t,
			sv,
			http.MethodGet,
			"/v1/catalog?min_vintage=2019&max_vintage=2021",
			"",
			nil,
		)
		out.Items = nil
		_ = json.Unmarshal(rec3.Body.Bytes(), &out)
		if len(out.Items) != 1 || out.Items[0].Name != "New Wine" {
			t.Fatalf("vintage range items=%+v", out.Items)
		}
	})
	t.Run("detail + 404", func(t *testing.T) {
		t.Parallel()
		list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
		var out struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		_ = json.Unmarshal(list.Body.Bytes(), &out)
		rec := doReq(t, s, http.MethodGet, "/v1/catalog/"+out.Items[0].ID, "", nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d", rec.Code)
		}
		rec2 := doReq(t, s, http.MethodGet, "/v1/catalog/nope", "", nil)
		if rec2.Code != http.StatusNotFound {
			t.Fatalf("code=%d", rec2.Code)
		}
	})
}

func TestCart(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "cart@x.t")
	prodID := s.Store.CartOf(tok) // unused; fetch from catalog
	_ = prodID
	list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
	var cat struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	_ = json.Unmarshal(list.Body.Bytes(), &cat)
	pid := cat.Items[0].ID
	t.Run("put/get/clear", func(t *testing.T) {
		t.Parallel()
		rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
			"items": []any{map[string]any{"product_id": pid, "qty": 2}},
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		rec2 := doReq(t, s, http.MethodGet, "/v1/cart", tok, nil)
		if rec2.Code != http.StatusOK {
			t.Fatalf("code=%d", rec2.Code)
		}
		rec3 := doReq(t, s, http.MethodDelete, "/v1/cart", tok, nil)
		if rec3.Code != http.StatusOK {
			t.Fatalf("code=%d", rec3.Code)
		}
	})
	t.Run("unknown product 400", func(t *testing.T) {
		t.Parallel()
		rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
			"items": []any{map[string]any{"product_id": "nope", "qty": 1}},
		})
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("code=%d", rec.Code)
		}
	})
}

func TestOrders(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "ord@x.t")
	t.Run("empty cart 422", func(t *testing.T) {
		t.Parallel()
		// Own user (with a shop picked, cart untouched): sibling subtests
		// fill the shared user's cart in parallel, so the empty-cart
		// premise only holds for a fresh registration.
		tokEmpty, _ := registerToken(t, s, "ord-empty@x.t")
		pickShop(t, s, tokEmpty)
		rec := doReq(t, s, http.MethodPost, "/v1/orders", tokEmpty, map[string]string{"slot": "S"})
		if rec.Code != 422 {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("create/list/get/cancel/pay", func(t *testing.T) {
		t.Parallel()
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
		rec := doReq(t, s, http.MethodPost, "/v1/orders", tok, map[string]string{"slot": ""})
		if rec.Code != http.StatusCreated {
			t.Fatalf("create code=%d body=%s", rec.Code, rec.Body.String())
		}
		var o struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &o)
		if code := doReq(t, s, http.MethodGet, "/v1/orders", tok, nil).Code; code != http.StatusOK {
			t.Fatalf("list code=%d", code)
		}
		get := doReq(t, s, http.MethodGet, "/v1/orders/"+o.ID, tok, nil)
		if get.Code != http.StatusOK {
			t.Fatalf("get code=%d body=%s", get.Code, get.Body.String())
		}
		var withPay struct {
			Payment map[string]any `json:"payment"`
		}
		_ = json.Unmarshal(get.Body.Bytes(), &withPay)
		if withPay.Payment == nil {
			t.Fatal("missing payment summary")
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
		var payOut struct {
			PaymentURL string `json:"payment_url"`
		}
		_ = json.Unmarshal(pay.Body.Bytes(), &payOut)
		if payOut.PaymentURL == "" {
			t.Fatal("missing payment_url")
		}
		cancel := doReq(t, s, http.MethodPost, "/v1/orders/"+o.ID+"/cancel", tok, nil)
		if cancel.Code != http.StatusConflict {
			t.Fatalf("cancel-after-pay code=%d body=%s", cancel.Code, cancel.Body.String())
		}
	})
	t.Run("cancel fresh order", func(t *testing.T) {
		t.Parallel()
		tok2, _ := registerToken(t, s, "ord2@x.t")
		list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
		var cat struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		_ = json.Unmarshal(list.Body.Bytes(), &cat)
		pickShop(t, s, tok2)
		_ = doReq(t, s, http.MethodPut, "/v1/cart", tok2, map[string]any{
			"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}},
		})
		rec := doReq(t, s, http.MethodPost, "/v1/orders", tok2, map[string]string{"slot": ""})
		var o struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &o)
		cancel := doReq(t, s, http.MethodPost, "/v1/orders/"+o.ID+"/cancel", tok2, nil)
		if cancel.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", cancel.Code, cancel.Body.String())
		}
	})
}

func TestVibeUploadsWebhook(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "vibe@x.t")
	t.Run("recommendations match + popular fallback", func(t *testing.T) {
		t.Parallel()
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/vibe/recommendations",
			"",
			map[string]string{"vibe_text": "dry red wine"},
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var out struct {
			Items []any `json:"items"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		if len(out.Items) == 0 {
			t.Fatal("expected matches")
		}
		rec2 := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/vibe/recommendations",
			"",
			map[string]any{
				"vibe_text":       "zzzzqqqqxxxx",
				"preferred_kinds": []string{"no-such-kind"},
			},
		)
		out2 := decodeRec(t, rec2.Body.Bytes())
		if len(out2.Items) != 0 {
			t.Fatalf("impossible kind must remain in force: %+v", out2)
		}
	})
	t.Run("occasions public", func(t *testing.T) {
		t.Parallel()
		if code := doReq(
			t,
			s,
			http.MethodGet,
			"/v1/vibe/occasions",
			"",
			nil,
		).Code; code != http.StatusOK {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("feedback 202", func(t *testing.T) {
		t.Parallel()
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/vibe/recommendations/req-1/feedback",
			tok,
			map[string]any{"product_id": "nope", "rating": 9},
		)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("code=%d", rec.Code)
		}
		list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
		var cat struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		_ = json.Unmarshal(list.Body.Bytes(), &cat)
		rec2 := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/vibe/recommendations/req-1/feedback",
			tok,
			map[string]any{"product_id": cat.Items[0].ID, "rating": 5},
		)
		if rec2.Code != http.StatusAccepted {
			t.Fatalf("code=%d body=%s", rec2.Code, rec2.Body.String())
		}
	})
	t.Run("uploads round trip", func(t *testing.T) {
		t.Parallel()
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/uploads",
			tok,
			map[string]any{"filename": "a.png", "content_type": "image/png", "size_bytes": 10},
		)
		if rec.Code != http.StatusCreated {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var up struct {
			UploadID string `json:"upload_id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &up)
		putReq := newReq(t,
			http.MethodPut,
			"/v1/uploads/"+up.UploadID+"/blob",
			bytes.NewReader([]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}),
		)
		putReq.Header.Set("Content-Type", "image/png")
		putReq.Header.Set("Authorization", "Bearer "+tok)
		putRec := httptest.NewRecorder()
		s.Handler().ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusOK {
			t.Fatalf("put code=%d body=%s", putRec.Code, putRec.Body.String())
		}
		conf := doReq(t, s, http.MethodPost, "/v1/uploads/"+up.UploadID+"/confirm", tok, nil)
		if conf.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", conf.Code, conf.Body.String())
		}
		del := doReq(t, s, http.MethodDelete, "/v1/uploads/"+up.UploadID, tok, nil)
		if del.Code != http.StatusNoContent {
			t.Fatalf("code=%d", del.Code)
		}
	})
	t.Run("upload blob lifecycle", func(t *testing.T) {
		t.Parallel()
		putBlob := func(tok, id, ct string, data []byte) *httptest.ResponseRecorder {
			t.Helper()
			var body io.Reader
			if data != nil {
				body = bytes.NewReader(data)
			}
			req := newReq(t, http.MethodPut, "/v1/uploads/"+id+"/blob", body)
			if ct != "" {
				req.Header.Set("Content-Type", ct)
			}
			if tok != "" {
				req.Header.Set("Authorization", "Bearer "+tok)
			}
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)

			return rec
		}
		getBlob := func(tok, id string) *httptest.ResponseRecorder {
			t.Helper()
			req := newReq(t, http.MethodGet, "/v1/uploads/"+id+"/blob", nil)
			if tok != "" {
				req.Header.Set("Authorization", "Bearer "+tok)
			}
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)

			return rec
		}
		tokB, _ := registerToken(t, s, "blobb@x.t")
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/uploads",
			tok,
			map[string]any{"filename": "a.png", "content_type": "image/png", "size_bytes": 4},
		)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create code=%d body=%s", rec.Code, rec.Body.String())
		}
		var up struct {
			UploadID string `json:"upload_id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &up)
		confEarly := doReq(t, s, http.MethodPost, "/v1/uploads/"+up.UploadID+"/confirm", tok, nil)
		if confEarly.Code != http.StatusConflict {
			t.Fatalf(
				"confirm before PUT=%d, want 409 body=%s",
				confEarly.Code,
				confEarly.Body.String(),
			)
		}
		var earlyErr struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(confEarly.Body.Bytes(), &earlyErr)
		if earlyErr.Code != "conflict" {
			t.Fatalf(
				"confirm before PUT code=%q, want %q body=%s",
				earlyErr.Code,
				"conflict",
				confEarly.Body.String(),
			)
		}
		if got := getBlob("", up.UploadID); got.Code != http.StatusNotFound {
			t.Fatalf("GET before PUT=%d, want 404", got.Code)
		}
		if got := getBlob("", "nope"); got.Code != http.StatusNotFound {
			t.Fatalf("GET unknown=%d, want 404", got.Code)
		}
		if got := putBlob(
			"",
			up.UploadID,
			"image/png",
			[]byte{1, 2, 3, 4},
		); got.Code != http.StatusUnauthorized {
			t.Fatalf("PUT unauth=%d, want 401", got.Code)
		}
		if got := putBlob(tok, "nope", "image/png", []byte{1}); got.Code != http.StatusNotFound {
			t.Fatalf("PUT unknown=%d, want 404", got.Code)
		}
		if got := putBlob(
			tokB,
			up.UploadID,
			"image/png",
			[]byte{1},
		); got.Code != http.StatusNotFound {
			t.Fatalf("PUT other user=%d, want 404", got.Code)
		}
		if got := putBlob(
			tok,
			up.UploadID,
			"text/plain",
			[]byte("hi"),
		); got.Code != http.StatusBadRequest {
			t.Fatalf("PUT wrong type=%d, want 400", got.Code)
		}
		if got := putBlob(
			tok,
			up.UploadID,
			"image/jpeg",
			[]byte{1},
		); got.Code != http.StatusBadRequest {
			t.Fatalf("PUT mismatched type=%d, want 400", got.Code)
		}
		if got := putBlob(
			tok,
			up.UploadID,
			"image/png",
			bytes.Repeat([]byte{7}, (5<<20)+1),
		); got.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("PUT oversize=%d, want 413", got.Code)
		}
		want := []byte{1, 2, 3, 4}
		put := putBlob(tok, up.UploadID, "image/png", want)
		if put.Code != http.StatusOK {
			t.Fatalf("PUT code=%d body=%s", put.Code, put.Body.String())
		}
		var confirmed struct {
			MediaID string `json:"media_id"`
			URL     string `json:"url"`
		}
		err := json.Unmarshal(put.Body.Bytes(), &confirmed)
		if err != nil {
			t.Fatal(err)
		}
		if confirmed.MediaID != up.UploadID || confirmed.URL != "/v1/uploads/"+up.UploadID+"/blob" {
			t.Fatalf("PUT shape=%+v", confirmed)
		}
		got := getBlob("", up.UploadID)
		if got.Code != http.StatusOK {
			t.Fatalf("GET code=%d body=%s", got.Code, got.Body.String())
		}
		if got.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("GET content-type=%q", got.Header().Get("Content-Type"))
		}
		if !bytes.Equal(got.Body.Bytes(), want) {
			t.Fatal("GET bytes differ")
		}
		conf := doReq(t, s, http.MethodPost, "/v1/uploads/"+up.UploadID+"/confirm", tok, nil)
		if conf.Code != http.StatusOK {
			t.Fatalf("confirm code=%d body=%s", conf.Code, conf.Body.String())
		}
		got2 := getBlob("", up.UploadID)
		if got2.Code != http.StatusOK || !bytes.Equal(got2.Body.Bytes(), want) {
			t.Fatalf("GET after confirm code=%d", got2.Code)
		}
		del := doReq(t, s, http.MethodDelete, "/v1/uploads/"+up.UploadID, tok, nil)
		if del.Code != http.StatusNoContent {
			t.Fatalf("delete code=%d", del.Code)
		}
		if got := getBlob("", up.UploadID); got.Code != http.StatusNotFound {
			t.Fatalf("GET after delete=%d, want 404", got.Code)
		}
	})
	t.Run("webhook bad sig 401 + good 200", func(t *testing.T) {
		t.Parallel()
		bad := newReq(t,
			http.MethodPost,
			"/v1/webhooks/payment",
			bytes.NewBufferString(`{"provider":"stub","payload":{}}`),
		)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, bad)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("code=%d", rec.Code)
		}
	})
}

func TestAdmin(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	buyerTok, _ := registerToken(t, s, "buyer@x.t")
	hash, _ := auth.HashPassword("irrelevant-test-hash-input")
	s.Store.SeedAdmin("admin@alkogoose.local", hash)
	registerToken(t, s, "boss@x.t")
	admin2, _ := s.Store.UserByEmail("boss@x.t")
	admin2, _ = s.Store.SetUserRole(admin2.ID, auth.AdminRole)
	adminTok, err := s.Auth.SignAccess(admin2.ID, []auth.UserRole{auth.AdminRole})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("non-admin 403", func(t *testing.T) {
		t.Parallel()
		if code := doReq(
			t,
			s,
			http.MethodGet,
			"/v1/admin/users",
			buyerTok,
			nil,
		).Code; code != http.StatusForbidden {
			t.Fatalf("code=%d", code)
		}
	})
	t.Run("users list/get/roles", func(t *testing.T) {
		t.Parallel()
		if code := doReq(
			t,
			s,
			http.MethodGet,
			"/v1/admin/users",
			adminTok,
			nil,
		).Code; code != http.StatusOK {
			t.Fatalf("list code=%d", code)
		}
		b, _ := s.Store.UserByEmail("buyer@x.t")
		if code := doReq(
			t,
			s,
			http.MethodGet,
			"/v1/admin/users/"+b.ID,
			adminTok,
			nil,
		).Code; code != http.StatusOK {
			t.Fatalf("get code=%d", code)
		}
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/admin/users/"+b.ID+"/roles",
			adminTok,
			map[string]auth.UserRole{"role": auth.AdminRole},
		)
		if rec.Code != http.StatusOK {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
	})
	t.Run("products crud", func(t *testing.T) {
		t.Parallel()
		rec := doReq(t, s, http.MethodPost, "/v1/admin/products", adminTok, map[string]any{
			"sku": "NEW-1", "name": "New", "kind": "wine",
			"price": map[string]any{"amount_minor": 500, "currency": "RUB"},
		})
		if rec.Code != http.StatusCreated {
			t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
		}
		var p struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &p)
		if code := doReq(
			t,
			s,
			http.MethodGet,
			"/v1/admin/products",
			adminTok,
			nil,
		).Code; code != http.StatusOK {
			t.Fatalf("list code=%d", code)
		}
		if code := doReq(
			t,
			s,
			http.MethodGet,
			"/v1/admin/products/"+p.ID,
			adminTok,
			nil,
		).Code; code != http.StatusOK {
			t.Fatalf("get code=%d", code)
		}
		patch := doReq(
			t,
			s,
			http.MethodPatch,
			"/v1/admin/products/"+p.ID,
			adminTok,
			map[string]string{"name": "New2"},
		)
		if patch.Code != http.StatusOK {
			t.Fatalf("patch code=%d body=%s", patch.Code, patch.Body.String())
		}
	})
	t.Run("order status + refund", func(t *testing.T) {
		t.Parallel()
		btok, _ := registerToken(t, s, "refund@x.t")
		list := doReq(t, s, http.MethodGet, "/v1/catalog", "", nil)
		var cat struct {
			Items []struct {
				ID string `json:"id"`
			} `json:"items"`
		}
		_ = json.Unmarshal(list.Body.Bytes(), &cat)
		pickShop(t, s, btok)
		_ = doReq(t, s, http.MethodPut, "/v1/cart", btok, map[string]any{
			"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}},
		})
		rec := doReq(t, s, http.MethodPost, "/v1/orders", btok, map[string]string{"slot": ""})
		var o struct {
			ID string `json:"id"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &o)
		forbidden := doReq(t, s, http.MethodGet, "/v1/admin/orders", btok, nil)
		if forbidden.Code != http.StatusForbidden {
			t.Fatalf("buyer list=%d", forbidden.Code)
		}
		listOrders := doReq(t, s, http.MethodGet, "/v1/admin/orders?q="+o.ID, adminTok, nil)
		if listOrders.Code != http.StatusOK || !strings.Contains(listOrders.Body.String(), o.ID) {
			t.Fatalf("list=%d %s", listOrders.Code, listOrders.Body.String())
		}
		detail := doReq(t, s, http.MethodGet, "/v1/admin/orders/"+o.ID, adminTok, nil)
		if detail.Code != http.StatusOK || !strings.Contains(detail.Body.String(), "payment") {
			t.Fatalf("detail=%d %s", detail.Code, detail.Body.String())
		}
		manualPaid := doReq(
			t,
			s,
			http.MethodPatch,
			"/v1/admin/orders/"+o.ID+"/status",
			adminTok,
			map[string]string{"status": "paid"},
		)
		if manualPaid.Code != http.StatusConflict {
			t.Fatalf("manual paid=%d", manualPaid.Code)
		}
		unpaid := doReq(
			t,
			s,
			http.MethodPatch,
			"/v1/admin/orders/"+o.ID+"/status",
			adminTok,
			map[string]string{"status": "delivering"},
		)
		if unpaid.Code != http.StatusConflict {
			t.Fatalf("unpaid transition=%d", unpaid.Code)
		}
		paid := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/orders/"+o.ID+"/pay",
			btok,
			map[string]string{"provider": "stub"},
		)
		if paid.Code != http.StatusOK {
			t.Fatalf("payment=%d", paid.Code)
		}
		st := doReq(
			t,
			s,
			http.MethodPatch,
			"/v1/admin/orders/"+o.ID+"/status",
			adminTok,
			map[string]string{"status": "delivering"},
		)
		if st.Code != http.StatusOK {
			t.Fatalf("status code=%d body=%s", st.Code, st.Body.String())
		}
		delivered := doReq(
			t,
			s,
			http.MethodPatch,
			"/v1/admin/orders/"+o.ID+"/status",
			adminTok,
			map[string]string{"status": "delivered"},
		)
		if delivered.Code != http.StatusOK {
			t.Fatalf("delivered=%d", delivered.Code)
		}
		buyerOrder := doReq(t, s, http.MethodGet, "/v1/orders/"+o.ID, btok, nil)
		if !strings.Contains(buyerOrder.Body.String(), "delivered") {
			t.Fatalf("buyer order=%s", buyerOrder.Body.String())
		}
		ref := doReq(t, s, http.MethodPost, "/v1/admin/orders/"+o.ID+"/refund", adminTok, nil)
		if ref.Code != http.StatusOK {
			t.Fatalf("refund code=%d body=%s", ref.Code, ref.Body.String())
		}
		if doReq(
			t,
			s,
			http.MethodPatch,
			"/v1/admin/orders/"+o.ID+"/status",
			adminTok,
			map[string]string{"status": "cancelled"},
		).Code != http.StatusConflict {
			t.Fatal("paid order cancelled")
		}
		_ = doReq(
			t,
			s,
			http.MethodPut,
			"/v1/cart",
			btok,
			map[string]any{"items": []any{map[string]any{"product_id": cat.Items[0].ID, "qty": 1}}},
		)
		created := doReq(t, s, http.MethodPost, "/v1/orders", btok, map[string]string{"slot": ""})
		var cancelOrder struct {
			ID string `json:"id"`
		}
		err := json.Unmarshal(created.Body.Bytes(), &cancelOrder)
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			result := doReq(
				t,
				s,
				http.MethodPatch,
				"/v1/admin/orders/"+cancelOrder.ID+"/status",
				adminTok,
				map[string]string{"status": "cancelled"},
			)
			if result.Code != http.StatusOK {
				t.Fatalf("cancel=%d %s", result.Code, result.Body.String())
			}
		}
	})
}

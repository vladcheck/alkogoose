package gateway

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
)

func TestAdminProductPriceSign(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	hash, _ := auth.HashPassword("x")
	s.Store.SeedAdmin("root@x.t", hash)
	admin, _ := s.Store.UserByEmail("root@x.t")
	tok, err := s.Auth.SignAccess(admin.ID, []auth.UserRole{auth.AdminRole})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		amount int64
	}{
		{"negative", -5},
		{"zero", 0},
	} {
		if code := doReq(t, s, http.MethodPost, "/v1/admin/products", tok, map[string]any{
			"sku": "NEG-" + tc.name, "name": "N", "kind": "wine",
			"price": map[string]any{"amount_minor": tc.amount, "currency": "RUB"},
		}).Code; code != http.StatusBadRequest {
			t.Fatalf("create %s: code=%d, want 400", tc.name, code)
		}
	}
	// valid baseline + patch rejected
	rec := doReq(t, s, http.MethodPost, "/v1/admin/products", tok, map[string]any{
		"sku": "OK-1", "name": "N", "kind": "wine",
		"price": map[string]any{"amount_minor": 500, "currency": "RUB"},
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("baseline create code=%d", rec.Code)
	}
	var created struct {
		ID string `json:"id"`
	}
	err = json.Unmarshal(rec.Body.Bytes(), &created)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		amount int64
	}{
		{"negative", -1},
		{"zero", 0},
	} {
		req := map[string]any{"price": map[string]any{"amount_minor": tc.amount, "currency": "RUB"}}
		code := doReq(t, s, http.MethodPatch, "/v1/admin/products/"+created.ID, tok, req).Code
		if code != http.StatusBadRequest {
			t.Fatalf("patch %s: code=%d, want 400", tc.name, code)
		}
	}
}

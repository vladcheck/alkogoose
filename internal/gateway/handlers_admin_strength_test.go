package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestAdminProductStrength(t *testing.T) {
	t.Parallel()
	s := New(store.NewMemory(), auth.NewManager("test"), "test")
	create := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"/",
			strings.NewReader(body),
		)
		w := httptest.NewRecorder()
		s.handleAdminProductCreate(w, r)

		return w
	}
	for _, tc := range []struct {
		name, extra, mode string
		bp                *int
		status            int
	}{
		{"unknown", "", "unknown", nil, 201},
		{"zero", `,"abv_bp":0`, "exact", new(0), 201},
		{"trace", `,"abv_bp":3,"abv_mode":"max","non_alcoholic":true`, "max", new(3), 201},
		{"invalid", `,"abv_bp":500,"non_alcoholic":true`, "", nil, 400},
		{"mode", `,"abv_mode":"invalid"`, "", nil, 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := create(
				`{"sku":"` + tc.name + `","name":"test","kind":"beer","price":{"amount_minor":100,"currency":"RUB"}` + tc.extra + `}`,
			)
			if w.Code != tc.status {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if tc.status != 201 {
				return
			}
			var got map[string]any
			err := json.Unmarshal(w.Body.Bytes(), &got)
			if err != nil {
				t.Fatal(err)
			}
			if got["abv_mode"] != tc.mode {
				t.Fatalf("mode: %v", got)
			}
			bp, ok := got["abv_bp"]
			if tc.bp == nil {
				if ok {
					t.Fatalf("unknown strength present: %v", got)
				}
			} else if !ok || bp != float64(*tc.bp) {
				t.Fatalf("strength: %v", got)
			}
		})
	}
	w := create(
		`{"sku":"patch","name":"test","kind":"beer","price":{"amount_minor":100,"currency":"RUB"},"abv_bp":500}`,
	)
	if w.Code != http.StatusCreated {
		t.Fatalf("create: %s", w.Body)
	}
	var product struct {
		ID string `json:"id"`
	}
	err := json.Unmarshal(w.Body.Bytes(), &product)
	if err != nil {
		t.Fatal(err)
	}
	patch := func(body string) map[string]any {
		r := httptest.NewRequestWithContext(
			t.Context(),
			http.MethodPatch,
			"/",
			strings.NewReader(body),
		)
		r.SetPathValue("id", product.ID)
		out := httptest.NewRecorder()
		s.handleAdminProductPatch(out, r)
		if out.Code != http.StatusOK {
			t.Fatalf("patch %d: %s", out.Code, out.Body)
		}
		var got map[string]any
		err := json.Unmarshal(out.Body.Bytes(), &got)
		if err != nil {
			t.Fatal(err)
		}

		return got
	}
	got := patch(`{"name":"updated"}`)
	if got["abv_bp"] != float64(500) || got["abv_mode"] != "exact" {
		t.Fatalf("strength lost: %v", got)
	}
	got = patch(`{"abv_bp":0}`)
	if got["abv_bp"] != float64(0) || got["abv_mode"] != "exact" {
		t.Fatalf("zero lost: %v", got)
	}
	got = patch(`{"abv_mode":"unknown"}`)
	if _, ok := got["abv_bp"]; ok || got["abv_mode"] != "unknown" {
		t.Fatalf("clear failed: %v", got)
	}
}

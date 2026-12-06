package gateway

import (
	"net/http"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibeAlternativePrices(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	for _, p := range []store.Product{
		{SKU: "beer-ok", Name: "Beer inexpensive", Kind: "beer", PriceMinor: 29000},
		{SKU: "beer-high", Name: "Beer expensive", Kind: "beer", PriceMinor: 40000},
		{SKU: "cider-ok", Name: "Cider inexpensive", Kind: "cider", PriceMinor: 59000},
		{SKU: "cider-high", Name: "Cider expensive", Kind: "cider", PriceMinor: 61000},
	} {
		p.Currency = "RUB"
		p.InStock = true
		st.SeedProduct(p)
	}
	st.SeedShops()
	s := New(st, auth.NewManager("test"), "test")
	res := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations",
		"",
		map[string]any{"vibe_text": "пиво до 300 ₽ или сидр до 600 ₽", "limit": 20},
	)
	if res.Code != http.StatusOK {
		t.Fatalf("status %d: %s", res.Code, res.Body)
	}
	got := decodeRec(t, res.Body.Bytes())
	if len(got.Items) != 2 {
		t.Fatalf("expected both eligible branches: %s", res.Body)
	}
	for _, item := range got.Items {
		name, _ := item.Card["name"].(string)
		if name != "Beer inexpensive" && name != "Cider inexpensive" {
			t.Fatalf("ineligible: %s", res.Body)
		}
	}
	scoped := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
		"vibe_text": "пиво до 300 ₽ или сидр до 600 ₽", "limit": 20,
		"preferred_kinds": []string{"cider"}, "max_price": 60000,
	})
	filtered := decodeRec(t, scoped.Body.Bytes())
	if len(filtered.Items) != 1 || filtered.Items[0].Card["name"] != "Cider inexpensive" {
		t.Fatalf("API intersection failed: %s", scoped.Body)
	}
	capped := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
		"vibe_text": "пиво или сидр, до 300 ₽", "limit": 20,
	})
	filtered = decodeRec(t, capped.Body.Bytes())
	if len(filtered.Items) != 1 || filtered.Items[0].Card["name"] != "Beer inexpensive" {
		t.Fatalf("shared cap failed: %s", capped.Body)
	}
}

package gateway

import (
	"net/http"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibePrefersConfirmedZeroAtEqualScore(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	for _, p := range []store.Product{
		{SKU: "a-trace", Name: "Same", Kind: "beer", AbvMode: "max", AbvBp: 3, NonAlcoholic: true},
		{SKU: "z-zero", Name: "Same", Kind: "beer", AbvMode: "exact", NonAlcoholic: true},
	} {
		p.PriceMinor = 10000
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
		map[string]any{"vibe_text": "безалк", "limit": 2},
	)
	got := decodeRec(t, res.Body.Bytes())
	if len(got.Items) != 2 || got.Items[0].Card["abv_bp"] != float64(0) {
		t.Fatalf("expected confirmed zero first: %s", res.Body)
	}
}

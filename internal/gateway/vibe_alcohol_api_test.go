package gateway

import (
	"net/http"
	"slices"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibeAlcoholEvidence(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	for _, p := range []store.Product{
		{SKU: "zero", Name: "Zero", Kind: "beer", AbvMode: "exact", NonAlcoholic: true},
		{SKU: "trace", Name: "Misleading 0.0", Kind: "beer", AbvMode: "max", AbvBp: 3, NonAlcoholic: true},
		{SKU: "fortynine", Name: "Forty Nine", Kind: "beer", AbvMode: "exact", AbvBp: 49, NonAlcoholic: true},
		{SKU: "fiftyone", Name: "Fifty One", Kind: "beer", AbvMode: "exact", AbvBp: 51},
		{SKU: "one", Name: "One Percent", Kind: "beer", AbvMode: "exact", AbvBp: 100},
		{SKU: "four", Name: "Four Percent", Kind: "beer", AbvMode: "exact", AbvBp: 400},
		{SKU: "fifty", Name: "Fifty", Kind: "cider", AbvMode: "exact", AbvBp: 50, NonAlcoholic: true},
		{SKU: "unclassified", Name: "Unclassified", Kind: "beer", AbvMode: "exact", AbvBp: 50},
		{SKU: "strong", Name: "Strong", Kind: "beer", AbvBp: 500},
		{SKU: "unknown", Name: "Unknown", Kind: "beer"},
	} {
		p.PriceMinor = 10000
		p.Currency = "RUB"
		p.InStock = true
		st.SeedProduct(p)
	}
	st.SeedShops()
	s := New(st, auth.NewManager("test"), "test")
	for _, tc := range []struct {
		query   string
		allowed []string
		empty   bool
	}{
		{"хочу безалкоголького", []string{"Zero", "Misleading 0.0", "Forty Nine", "Fifty"}, false},
		{"безалкогольного", []string{"Zero", "Misleading 0.0", "Forty Nine", "Fifty"}, false},
		{"безалк", []string{"Zero", "Misleading 0.0", "Forty Nine", "Fifty"}, false},
		{"б/а пиво", []string{"Zero", "Misleading 0.0", "Forty Nine"}, false},
		{"безалкогольное, но без пива", []string{"Fifty"}, false},
		{"за рулём, ничего с алкоголем", []string{"Zero"}, false},
		{"от 0 до 1%", []string{"Zero", "Misleading 0.0", "Forty Nine", "Fifty", "Fifty One", "One Percent", "Unclassified"}, false},
		{"думал взять 5%, хотя нет, только 0%", []string{"Zero"}, false},
		{"0", nil, true},
		{"0 ₽", nil, true},
		{"без этанола", nil, true},
		{"строго 0,0%", []string{"Zero"}, false},
		{"без алкоголя: пиво или сидр", []string{"Zero"}, false},
		{"пиво или сидр, без алкоголя", []string{"Zero"}, false},
		{"пиво или сидр без алкоголя", nil, true},
		{"пиво до 0,5%", []string{"Zero", "Misleading 0.0", "Forty Nine", "Unclassified"}, false},
		{"безалкогольное, но крепче 5%", nil, true},
	} {
		t.Run(tc.query, func(t *testing.T) {
			t.Parallel()
			res := doReq(
				t,
				s,
				http.MethodPost,
				"/v1/vibe/recommendations",
				"",
				map[string]any{"vibe_text": tc.query, "limit": 20},
			)
			if res.Code != http.StatusOK {
				t.Fatalf("HTTP %d: %s", res.Code, res.Body)
			}
			got := decodeRec(t, res.Body.Bytes())
			if tc.empty {
				if len(got.Items) != 0 || got.Hint == "" {
					t.Fatalf("expected explanation: %s", res.Body)
				}

				return
			}
			if len(got.Items) == 0 {
				t.Fatalf("expected matches: %s", res.Body)
			}
			for _, item := range got.Items {
				name, _ := item.Card["name"].(string)
				if !slices.Contains(tc.allowed, name) {
					t.Errorf("unsafe item %q: %s", name, res.Body)
				}
			}
		})
	}
	for _, query := range []string{"не обязательно безалкогольное", "лёгкое пиво"} {
		res := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/vibe/recommendations",
			"",
			map[string]any{"vibe_text": query, "limit": 20},
		)
		got := decodeRec(t, res.Body.Bytes())
		found := false
		for _, item := range got.Items {
			if name, _ := item.Card["name"].(string); name == "Strong" || name == "Four Percent" ||
				name == "Unknown" {
				found = true
			}
		}
		if !found {
			t.Errorf("%q incorrectly imposed alcohol restriction: %s", query, res.Body)
		}
	}
}

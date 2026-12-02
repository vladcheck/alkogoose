package gateway

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

// vibeGoldenCase is one row of the golden set: a vibe query plus the
// kind/tags the top-1 recommendation must satisfy.
type vibeGoldenCase struct {
	Query          string   `json:"query"`
	OccasionTags   []string `json:"occasion_tags"`
	PreferredKinds []string `json:"preferred_kinds"`
	ExpectKinds    []string `json:"expect_kinds"`
	ExpectTags     []string `json:"expect_tags"`
	ExpectAll      bool     `json:"expect_all"`
	ExcludeTags    []string `json:"exclude_tags"`
	MaxPriceMinor  int64    `json:"max_price_minor"`
	ExpectVintage  int      `json:"expect_vintage"`
}

// vibeGoldenHit reports whether the top product satisfies the case.
func vibeGoldenHit(top store.Product, c vibeGoldenCase) bool {
	if len(c.ExpectKinds) > 0 && !slices.Contains(c.ExpectKinds, top.Kind) {
		return false
	}
	hay := strings.ToLower(
		strings.Join(top.Tags, " ") + " " + top.Name + " " + top.Description,
	)
	if len(c.ExpectTags) > 0 && !vibeGoldenTagsHit(hay, c) {
		return false
	}
	for _, ban := range c.ExcludeTags {
		if strings.Contains(hay, strings.ToLower(ban)) {
			return false
		}
	}
	if c.MaxPriceMinor > 0 && top.PriceMinor > c.MaxPriceMinor {
		return false
	}
	if c.ExpectVintage > 0 && top.VintageYear != c.ExpectVintage {
		return false
	}

	return true
}

// vibeGoldenTagsHit checks the tag expectations: all of them when the case
// asks for AND-semantics, any of them otherwise.
func vibeGoldenTagsHit(hay string, c vibeGoldenCase) bool {
	if c.ExpectAll {
		for _, want := range c.ExpectTags {
			if !strings.Contains(hay, strings.ToLower(want)) {
				return false
			}
		}

		return true
	}
	for _, want := range c.ExpectTags {
		if strings.Contains(hay, strings.ToLower(want)) {
			return true
		}
	}

	return false
}

// vibeGoldenWild reports whether the case belongs to the wild subset:
// typo, negation, price, vintage or AND-semantics expectations.
func vibeGoldenWild(c vibeGoldenCase) bool {
	return c.ExpectAll || len(c.ExcludeTags) > 0 || c.MaxPriceMinor > 0 || c.ExpectVintage > 0
}

// minVibeGoldenHitRate is the acceptance bar for the rule-based vibe engine.
// Measured 1.000 top-1 hit-rate on the 64-case golden set against the seeded
// 200-product catalog via rankRecommendations (AND-semantics on wild cases);
// the bar stays at 0.8 to leave headroom for catalog churn.
const minVibeGoldenHitRate = 0.8

func TestVibeGoldenHitRate(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("testdata", "vibe_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Cases []vibeGoldenCase `json:"cases"`
	}
	err = json.Unmarshal(raw, &payload)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload.Cases) < 40 {
		t.Fatalf("golden set too small: %d cases, want >= 40", len(payload.Cases))
	}

	st := store.NewMemory()
	if added := st.SeedCatalog(); added == 0 {
		t.Fatal("SeedCatalog added 0 products")
	}
	products, _ := st.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 1, 1000)
	if len(products) == 0 {
		t.Fatal("empty catalog")
	}

	hits := 0
	wildHits := 0
	wildTotal := 0
	for i, c := range payload.Cases {
		if strings.TrimSpace(c.Query) == "" {
			t.Fatalf("case %d has empty query", i)
		}
		if len(c.ExpectKinds) == 0 && len(c.ExpectTags) == 0 {
			t.Fatalf("case %d (%q) has no expectations", i, c.Query)
		}
		words, vc := vibeParseQuery(c.Query)
		ranked := rankRecommendations(
			products,
			words,
			c.OccasionTags,
			c.PreferredKinds,
			0,
			3,
			vc,
			nil,
		)
		if len(ranked) == 0 {
			t.Errorf("case %d (%q): no recommendations", i, c.Query)

			continue
		}
		if vibeGoldenWild(c) {
			wildTotal++
		}
		if vibeGoldenHit(ranked[0].p, c) {
			hits++
			if vibeGoldenWild(c) {
				wildHits++
			}
		} else {
			topTags := strings.Join(ranked[0].p.Tags, ",")
			t.Errorf(
				"case %d (%q): miss top-1 kind=%q tags=[%s] want kinds=%v tags=%v",
				i, c.Query, ranked[0].p.Kind, topTags, c.ExpectKinds, c.ExpectTags,
			)
		}
	}
	rate := float64(hits) / float64(len(payload.Cases))
	t.Logf(
		"vibe golden hit-rate: %d/%d = %.3f (bar %.2f)",
		hits,
		len(payload.Cases),
		rate,
		minVibeGoldenHitRate,
	)
	if wildTotal > 0 {
		t.Logf(
			"vibe wild hit-rate: %d/%d = %.3f",
			wildHits,
			wildTotal,
			float64(wildHits)/float64(wildTotal),
		)
	}
	if rate < minVibeGoldenHitRate {
		t.Fatalf("golden hit-rate %.3f below bar %.2f", rate, minVibeGoldenHitRate)
	}
}

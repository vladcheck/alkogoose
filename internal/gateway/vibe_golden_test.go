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
}

// vibeGoldenHit reports whether the top product satisfies the case.
func vibeGoldenHit(top store.Product, c vibeGoldenCase) bool {
	if len(c.ExpectKinds) > 0 && !slices.Contains(c.ExpectKinds, top.Kind) {
		return false
	}
	if len(c.ExpectTags) > 0 {
		lowered := make([]string, 0, len(top.Tags))
		for _, tg := range top.Tags {
			lowered = append(lowered, strings.ToLower(tg))
		}
		ok := false
		for _, want := range c.ExpectTags {
			if slices.Contains(lowered, strings.ToLower(want)) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}

	return true
}

// minVibeGoldenHitRate is the bar for the rule-based v2 dictionary.
// Baseline (plain EN substring match, no dictionary): 0.21.
// Target after the RU/EN dictionary: >= 0.75.
const minVibeGoldenHitRate = 0.75

func TestVibeGoldenHitRate(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("testdata", "vibe_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		Cases []vibeGoldenCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Cases) < 40 {
		t.Fatalf("golden set too small: %d cases, want >= 40", len(payload.Cases))
	}

	st := store.NewMemory()
	if added := st.SeedCatalog(); added == 0 {
		t.Fatal("SeedCatalog added 0 products")
	}
	products, _ := st.ListProducts(store.ProductFilter{}, 1, 1000)
	if len(products) == 0 {
		t.Fatal("empty catalog")
	}

	hits := 0
	for i, c := range payload.Cases {
		if strings.TrimSpace(c.Query) == "" {
			t.Fatalf("case %d has empty query", i)
		}
		if len(c.ExpectKinds) == 0 && len(c.ExpectTags) == 0 {
			t.Fatalf("case %d (%q) has no expectations", i, c.Query)
		}
		words := vibeTokenize(c.Query)
		ranked := rankRecommendations(products, words, c.OccasionTags, c.PreferredKinds, 0, 3)
		if len(ranked) == 0 {
			t.Errorf("case %d (%q): no recommendations", i, c.Query)
			continue
		}
		if vibeGoldenHit(ranked[0].p, c) {
			hits++
		} else {
			topTags := strings.Join(ranked[0].p.Tags, ",")
			t.Errorf(
				"case %d (%q): miss top-1 kind=%q tags=[%s] want kinds=%v tags=%v",
				i, c.Query, ranked[0].p.Kind, topTags, c.ExpectKinds, c.ExpectTags,
			)
		}
	}
	rate := float64(hits) / float64(len(payload.Cases))
	t.Logf("vibe golden hit-rate: %d/%d = %.3f (bar %.2f)", hits, len(payload.Cases), rate, minVibeGoldenHitRate)
	if rate < minVibeGoldenHitRate {
		t.Fatalf("golden hit-rate %.3f below bar %.2f", rate, minVibeGoldenHitRate)
	}
}

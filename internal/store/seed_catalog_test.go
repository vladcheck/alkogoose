package store_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestSeedCatalog(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	if n := s.SeedCatalog(); n != 500 {
		t.Fatalf("SeedCatalog() = %d, want 500", n)
	}
	all, total := s.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 1, 1000)
	if total != 500 {
		t.Fatalf("total = %d, want 500", total)
	}
	if len(all) != 500 {
		t.Fatalf("listed = %d, want 500", len(all))
	}
	kinds := map[string]bool{}
	seen := map[string]bool{}
	for _, p := range all {
		kinds[p.Kind] = true
		if len(p.PhotoURLs) == 0 {
			t.Fatalf("product %s has no PhotoURLs", p.SKU)
		}
		for _, u := range p.PhotoURLs {
			if !strings.HasPrefix(u, "/img/") {
				continue
			}
			_, err := os.Stat(filepath.Join("..", "..", "web", "public", u))
			if err != nil {
				t.Errorf("product %s references missing file %s", p.SKU, u)
			}
		}
		if seen[p.SKU] {
			t.Fatalf("duplicate SKU %s", p.SKU)
		}
		seen[p.SKU] = true
	}
	for _, k := range []string{
		"wine", "beer", "spirits", "liqueur", "champagne", "cider",
		"whiskey", "vodka", "cognac", "rum", "gin", "tequila",
		"vermouth", "sake", "mead", "bitter",
	} {
		if !kinds[k] {
			t.Fatalf("kind %s missing", k)
		}
	}
	if n := s.SeedCatalog(); n != 0 {
		t.Fatalf("second SeedCatalog() = %d, want 0", n)
	}
	if _, total := s.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 1, 1000); total != 500 {
		t.Fatalf("total after reseed = %d, want 500", total)
	}
}

func TestSeedCatalogCuratedScenes(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	s.SeedCatalog()
	s.SeedShops()
	products, _ := s.ListProducts(store.ProductFilter{}, 1, 1000)
	want := map[string]string{
		"WINE-010": "sushi", "WINE-011": "sushi", "CHAMP-001": "sushi",
		"WINE-002": "tomato-pasta", "WINE-012": "tomato-pasta", "WINE-008": "tomato-pasta",
		"BEER-002": "cinema", "CIDER-001": "cinema", "LIQ-004": "cinema",
	}
	shopID := s.ListShops()[0].ID
	for _, p := range products {
		tag, ok := want[p.SKU]
		if !ok {
			continue
		}
		if !slices.Contains(p.Tags, tag) || s.StockOf(p.ID, shopID) < 1 {
			t.Errorf("%s: missing %s tag or Tverskaya stock", p.SKU, tag)
		}
		if p.SKU == "WINE-011" && (!slices.Contains(p.Tags, "white") ||
			!slices.Contains(p.Tags, "dry") || slices.Contains(p.Tags, "red")) {
			t.Errorf("%s: incorrect Riesling facts: %v", p.SKU, p.Tags)
		}
		if p.SKU == "WINE-012" && (!slices.Contains(p.Tags, "red") ||
			!slices.Contains(p.Tags, "dry") || slices.Contains(p.Tags, "white")) {
			t.Errorf("%s: incorrect Chianti facts: %v", p.SKU, p.Tags)
		}
		delete(want, p.SKU)
	}
	if len(want) != 0 {
		t.Errorf("missing curated SKUs: %v", want)
	}
}

package store_test

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestSeedCatalog(t *testing.T) {
	t.Parallel()
	s := store.NewMemory()
	if n := s.SeedCatalog(); n != 200 {
		t.Fatalf("SeedCatalog() = %d, want 200", n)
	}
	all, total := s.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 1, 1000)
	if total != 200 {
		t.Fatalf("total = %d, want 200", total)
	}
	if len(all) != 200 {
		t.Fatalf("listed = %d, want 200", len(all))
	}
	kinds := map[string]bool{}
	seen := map[string]bool{}
	for _, p := range all {
		kinds[p.Kind] = true
		if len(p.PhotoURLs) == 0 {
			t.Fatalf("product %s has no PhotoURLs", p.SKU)
		}
		if seen[p.SKU] {
			t.Fatalf("duplicate SKU %s", p.SKU)
		}
		seen[p.SKU] = true
	}
	for _, k := range []string{"wine", "beer", "spirits", "liqueur", "champagne", "cider"} {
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
	}, 1, 1000); total != 200 {
		t.Fatalf("total after reseed = %d, want 200", total)
	}
}

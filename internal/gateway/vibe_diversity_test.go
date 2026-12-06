package gateway

import (
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

func vibeCloneProduct(brand, kind, sku, id string) store.Product {
	return store.Product{
		ID: id, SKU: sku, Name: brand + " " + sku, Description: "вечерний напиток",
		Kind: kind, Brand: brand, AbvBp: 0, VolumeMl: 0, VintageYear: 0,
		PriceMinor: 1000, Currency: "RUB", Tags: []string{"вечер"},
		PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	}
}

// TestRankCapsSameLineClones pins diversity: near-identical same-line
// products tie on score, but the top-N must not fill up with clones.
func TestRankCapsSameLineClones(t *testing.T) {
	t.Parallel()
	products := []store.Product{
		vibeCloneProduct("Bepi", "liqueur", "B-1", "id-b1"),
		vibeCloneProduct("Bepi", "liqueur", "B-2", "id-b2"),
		vibeCloneProduct("Bepi", "liqueur", "B-3", "id-b3"),
		vibeCloneProduct("Bepi", "liqueur", "B-4", "id-b4"),
		vibeCloneProduct("Bepi", "liqueur", "B-5", "id-b5"),
		vibeCloneProduct("Torres", "wine", "T-1", "id-t1"),
		vibeCloneProduct("Marani", "wine", "M-1", "id-m1"),
	}
	ranked := rankRecommendations(
		products, []string{"вечер"}, nil, nil, 0, 4, vibeNoConstraints(), nil,
	)
	if len(ranked) != 4 {
		t.Fatalf("len(ranked) = %d, want 4 (backfilled)", len(ranked))
	}
	clones := 0
	for _, r := range ranked {
		if r.p.Brand == "Bepi" {
			clones++
		}
	}
	if clones > 2 {
		t.Fatalf("top-4 holds %d same-line clones, want at most 2", clones)
	}
}

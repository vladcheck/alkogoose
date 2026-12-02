package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

// TestPostgresEmbeddings round-trips vectors on a throwaway pgvector
// database (skips without one): upsert 3 products, overwrite one, and
// check cosine ordering. e1 < e2 < e3 by construction.
func TestPostgresEmbeddings(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	ctx := context.Background()

	mk := func(oneAt int) []float32 {
		v := make([]float32, 384)
		v[oneAt] = 1

		return v
	}
	embProduct := func(sku, name, kind string, price int64) store.Product {
		return store.Product{
			ID: "", SKU: sku, Name: name, Description: "", Kind: kind, Brand: "",
			AbvBp: 0, VolumeMl: 0, VintageYear: 0, PriceMinor: price, Currency: "RUB",
			Tags: nil, PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
		}
	}
	p1 := st.SeedProduct(embProduct("EMB-1", "Dry Red", "wine", 1000))
	p2 := st.SeedProduct(embProduct("EMB-2", "Lager", "beer", 200))
	p3 := st.SeedProduct(embProduct("EMB-3", "Oak", "spirits", 3000))
	for _, row := range []struct {
		id  string
		vec []float32
	}{{p1.ID, mk(0)}, {p2.ID, mk(1)}, {p3.ID, mk(2)}} {
		err := st.UpsertProductEmbedding(ctx, row.id, row.vec)
		if err != nil {
			t.Fatalf("upsert %s: %v", row.id, err)
		}
	}
	// Overwrite must replace, not duplicate.
	err := st.UpsertProductEmbedding(ctx, p1.ID, mk(5))
	if err != nil {
		t.Fatalf("overwrite: %v", err)
	}
	got, err := st.SimilarProducts(ctx, mk(5), 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].ProductID != p1.ID {
		t.Fatalf("nearest must be p1 after overwrite, got %+v", got)
	}
	if got[0].Distance != 0 {
		t.Fatalf("exact vector must score distance 0, got %v", got[0].Distance)
	}
	got, err = st.SimilarProducts(ctx, mk(1), 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ProductID != p2.ID || got[1].ProductID == p2.ID {
		t.Fatalf("limit/order broken: %+v", got)
	}
	_, err = st.SimilarProducts(ctx, nil, 5)
	if err != nil {
		t.Fatalf("empty vector must not error, got %v", err)
	}
}

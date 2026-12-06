package vibe

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vladcheck/alkogoose/internal/store"
)

var (
	// ErrReindexSetup marks missing embedder/store arguments.
	ErrReindexSetup = errors.New("vibe: reindex needs an embedder and a store")
	// ErrReindexCount marks an embedding-count mismatch for a batch.
	ErrReindexCount = errors.New("vibe: reindex vector count mismatch")
)

// EmbeddingText renders one product into a single indexable string.
// Names, descriptions, kinds and tags all feed the vector so Russian
// queries can meet English catalog vocabulary in embedding space.
func EmbeddingText(p store.Product) string {
	parts := []string{p.Name, p.Description, p.Kind, strings.Join(p.Tags, " ")}
	text := strings.TrimSpace(strings.Join(parts, " "))

	return strings.Join(strings.Fields(text), " ")
}

// EmbeddingStore persists and searches product vectors. Implemented by
// *store.Postgres; the memory store has no vectors and the gateway treats
// a missing implementation as dict-only mode.
type EmbeddingStore interface {
	UpsertProductEmbedding(ctx context.Context, productID string, vec []float32) error
	SimilarProducts(ctx context.Context, vec []float32, limit int) ([]store.ProductDistance, error)
	CountProductEmbeddings(ctx context.Context) (int, error)
}

// catalogLister is the read slice ReindexCatalog needs.
type catalogLister interface {
	ListProducts(f store.ProductFilter, page, pageSize int) ([]store.Product, int)
}

// ReindexProduct embeds one product and stores its vector.
func ReindexProduct(ctx context.Context, emb Embedder, st EmbeddingStore, p store.Product) error {
	if emb == nil || st == nil {
		return ErrReindexSetup
	}
	vecs, err := emb.Embed(ctx, []string{EmbeddingText(p)})
	if err != nil {
		return err
	}
	if len(vecs) != 1 {
		return fmt.Errorf("%w: got %d vectors for 1 product", ErrReindexCount, len(vecs))
	}

	return st.UpsertProductEmbedding(ctx, p.ID, vecs[0])
}

// ReindexCatalog embeds every product in batches and upserts the vectors.
// Returns the number of products indexed.
func ReindexCatalog(
	ctx context.Context,
	emb Embedder,
	lister catalogLister,
	st EmbeddingStore,
	batch int,
) (int, error) {
	if emb == nil || lister == nil || st == nil {
		return 0, ErrReindexSetup
	}
	if batch <= 0 {
		batch = 32
	}
	indexed := 0
	for page := 1; ; page++ {
		products, total := lister.ListProducts(store.ProductFilter{
			Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
			MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
		}, page, 500)
		if len(products) == 0 {
			break
		}
		for i := 0; i < len(products); i += batch {
			end := min(i+batch, len(products))
			chunk := products[i:end]
			texts := make([]string, 0, len(chunk))
			for _, p := range chunk {
				texts = append(texts, EmbeddingText(p))
			}
			vecs, err := emb.Embed(ctx, texts)
			if err != nil {
				return indexed, err
			}
			if len(vecs) != len(chunk) {
				return indexed, fmt.Errorf(
					"%w: got %d vectors for %d products",
					ErrReindexCount,
					len(vecs),
					len(chunk),
				)
			}
			for k, p := range chunk {
				err := st.UpsertProductEmbedding(ctx, p.ID, vecs[k])
				if err != nil {
					return indexed, err
				}
			}
			indexed += len(chunk)
		}
		if page*500 >= total {
			break
		}
	}

	return indexed, nil
}

// ProductStore is the write-side slice ReindexProduct/RefreshProduct need.
type ProductStore interface {
	EmbeddingStore
	ProductByID(id string) (store.Product, error)
}

// RefreshProduct re-embeds one product by id. A nil embedder or store is
// a silent no-op (dict-only mode).
func RefreshProduct(ctx context.Context, emb Embedder, st ProductStore, id string) error {
	if emb == nil || st == nil {
		return nil
	}
	p, err := st.ProductByID(id)
	if err != nil {
		return err
	}

	return ReindexProduct(ctx, emb, st, p)
}

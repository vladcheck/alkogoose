package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrEmptyEmbedding marks an upsert with no vector.
var ErrEmptyEmbedding = errors.New("store: empty embedding")

// ProductDistance pairs a product id with its pgvector cosine distance
// (<=>) to a query vector. Smaller is closer.
type ProductDistance struct {
	ProductID string
	Distance  float64
}

// formatVector renders float32s as a pgvector literal. %v round-trips
// float32 exactly; no pgvector client dependency is needed because the
// SQL casts the text parameter explicitly ($1::vector).
func formatVector(vec []float32) string {
	var b strings.Builder
	b.WriteByte('[')
	for i, f := range vec {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(float64(f), 'g', -1, 32))
	}
	b.WriteByte(']')

	return b.String()
}

// UpsertProductEmbedding stores (or replaces) one product vector.
// Requires migration 0007 (pgvector image); plain postgres errors here.
func (p *Postgres) UpsertProductEmbedding(
	ctx context.Context,
	productID string,
	vec []float32,
) error {
	if len(vec) == 0 {
		return fmt.Errorf("store: product %s: %w", productID, ErrEmptyEmbedding)
	}
	_, err := p.pool.Exec(
		ctx,
		`INSERT INTO product_embeddings(product_id, embedding, updated_at)
		 VALUES($1, $2::vector, now())
		 ON CONFLICT (product_id) DO UPDATE SET embedding = EXCLUDED.embedding, updated_at = now()`,
		productID,
		formatVector(vec),
	)

	return err
}

// CountProductEmbeddings returns the indexed vector count for the
// boot-time backfill check.
func (p *Postgres) CountProductEmbeddings(ctx context.Context) (int, error) {
	var n int
	err := p.pool.QueryRow(ctx, `SELECT count(*) FROM product_embeddings`).Scan(&n)

	return n, err
}

// SimilarProducts returns up to limit product ids ordered by cosine
// distance (<=>) to vec. hnsw.ef_search is raised to cover the whole
// shortlist: with the default 40 the approximate index can silently drop
// rows even when LIMIT exceeds the table size (observed on the 200-row
// catalog). Revisit when the catalog grows past ~10k rows.
func (p *Postgres) SimilarProducts(
	ctx context.Context,
	vec []float32,
	limit int,
) ([]ProductDistance, error) {
	if len(vec) == 0 || limit <= 0 {
		return nil, nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(ctx, `SET LOCAL hnsw.ef_search = 200`)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(
		ctx,
		`SELECT product_id, embedding <=> $1::vector AS dist
		 FROM product_embeddings
		 ORDER BY dist
		 LIMIT $2`,
		formatVector(vec),
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ProductDistance
	for rows.Next() {
		var pd ProductDistance
		err = rows.Scan(&pd.ProductID, &pd.Distance)
		if err != nil {
			return nil, err
		}
		out = append(out, pd)
	}
	err = rows.Err()
	if err != nil {
		return nil, err
	}

	return out, tx.Commit(ctx)
}

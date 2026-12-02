-- +goose Up
-- 0007: pgvector product embeddings for vibe hybrid ranking.
--
-- product_embeddings holds one dense vector per product, refreshed by the
-- vibe reindex path (ReindexProduct / ReindexCatalog). Requires the
-- pgvector image (pgvector/pgvector:0.8.1-pg16); the plain postgres image
-- cannot install the vector extension, so this migration fails on it.
-- HNSW params follow the pgvector docs for <1M rows: m=16,
-- ef_construction=64; cosine distance matches normalized TEI embeddings.
-- Dim 384 = paraphrase-multilingual-MiniLM-L12-v2 (BGE-M3/1024 was tried
-- first and OOM-killed under emulated amd64 TEI on 16GB host).
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE IF NOT EXISTS product_embeddings (
  product_id UUID PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
  embedding vector(384) NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS product_embeddings_hnsw
  ON product_embeddings USING hnsw (embedding vector_cosine_ops)
  WITH (m = 16, ef_construction = 64);

-- +goose Down
DROP INDEX IF EXISTS product_embeddings_hnsw;
DROP TABLE IF EXISTS product_embeddings;

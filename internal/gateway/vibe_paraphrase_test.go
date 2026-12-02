package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

// TestVibeParaphraseVectors proves the hybrid layer adds value: the
// paraphrase set is curated so dict-only ranking misses every case
// (asserted below — move a case to vibe_golden.json the day it passes
// without vectors), while the vector blend must take them all.
//
// Infra: VIBE_PGVECTOR_TEST=1 with TEST_DATABASE_URL pointing at a
// pgvector database (migration 0005) and VIBE_TEI_URL (default
// http://localhost:18081). Skips otherwise, so plain `go test` stays green.
// vectorInfra boots a throwaway pgvector database, seeds and reindexes the
// catalog, and returns the store, products and embedder. Skips the test when
// infra is missing so plain `go test` stays green.
func vectorInfra(t *testing.T) (*store.Postgres, []store.Product, *vibe.TEIEmbedder) {
	t.Helper()
	if os.Getenv("VIBE_PGVECTOR_TEST") != "1" {
		t.Skip("VIBE_PGVECTOR_TEST != 1: needs pgvector + TEI")
	}
	ctx := context.Background()
	teiURL := os.Getenv("VIBE_TEI_URL")
	if teiURL == "" {
		teiURL = "http://localhost:18081"
	}
	hctx, hcancel := context.WithTimeout(ctx, 10*time.Second)
	defer hcancel()
	req, err := http.NewRequestWithContext(hctx, http.MethodGet, teiURL+"/health", nil)
	if err != nil {
		t.Skipf("TEI health request: %v", err)
	}
	health, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Skipf("TEI unreachable at %s: %v", teiURL, err)
	}
	defer func() { _ = health.Body.Close() }()
	if health.StatusCode != http.StatusOK {
		t.Skipf("TEI unhealthy at %s: %s", teiURL, health.Status)
	}
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://alkogoose@localhost:5433/alkogoose?sslmode=disable"
	}
	dbName := fmt.Sprintf("pgvec_%d_%d", os.Getpid(), time.Now().UTC().UnixNano())
	err = createThrowawayDB(ctx, t, dsn, dbName)
	if err != nil {
		t.Skipf("pgvector unreachable: %v", err)
	}
	t.Cleanup(func() { dropThrowawayDB(context.Background(), dsn, dbName) })
	dsnDB := withDB(dsn, dbName)
	err = db.MigrateUp(dsnDB)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st, err := store.NewPostgres(ctx, dsnDB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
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
	emb := vibe.NewTEI(teiURL)
	start := time.Now()
	n, err := vibe.ReindexCatalog(ctx, emb, st, st, 32)
	if err != nil {
		t.Fatalf("reindex: %v", err)
	}
	t.Logf("reindexed %d products in %s", n, time.Since(start).Round(time.Millisecond))

	return st, products, emb
}

// vecScoresFor embeds one query and returns cosine similarities by product.
func vecScoresFor(
	t *testing.T,
	ctx context.Context,
	emb *vibe.TEIEmbedder,
	st *store.Postgres,
	query string,
) map[string]float64 {
	t.Helper()
	qvec, err := emb.Embed(ctx, []string{query})
	if err != nil || len(qvec) != 1 {
		t.Fatalf("embed %q: %v", query, err)
	}
	sims, err := st.SimilarProducts(ctx, qvec[0], 200)
	if err != nil {
		t.Fatalf("similar %q: %v", query, err)
	}
	out := make(map[string]float64, len(sims))
	for _, sm := range sims {
		out[sm.ProductID] = vibe.CosineSim(sm.Distance)
	}

	return out
}

func TestVibeParaphraseVectors(t *testing.T) {
	t.Parallel()
	st, products, emb := vectorInfra(t)
	ctx := context.Background()
	raw, err := os.ReadFile(filepath.Join("testdata", "vibe_paraphrase.json"))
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

	dictHits, vecHits := 0, 0
	for i, c := range payload.Cases {
		words, vc := vibeParseQuery(c.Query)
		dictRanked := rankRecommendations(
			products,
			words,
			c.OccasionTags,
			c.PreferredKinds,
			0,
			3,
			vc,
			nil,
		)
		if len(dictRanked) == 0 {
			t.Fatalf("case %d (%q): no dict recommendations", i, c.Query)
		}
		if vibeGoldenHit(dictRanked[0].p, c) {
			dictHits++
			t.Errorf(
				"case %d (%q): dict-only unexpectedly hits — move it to vibe_golden.json",
				i,
				c.Query,
			)
		} else {
			topTags := strings.Join(dictRanked[0].p.Tags, ",")
			t.Logf("case %d (%q): dict-only miss (want miss) top-1 kind=%q tags=[%s]",
				i, c.Query, dictRanked[0].p.Kind, topTags)
		}
		vecScores := vecScoresFor(t, ctx, emb, st, c.Query)
		ranked := rankRecommendations(
			products,
			words,
			c.OccasionTags,
			c.PreferredKinds,
			0,
			3,
			vc,
			vecScores,
		)
		if len(ranked) == 0 {
			t.Fatalf("case %d (%q): no vector recommendations", i, c.Query)
		}
		top := ranked[0]
		if vibeGoldenHit(top.p, c) {
			vecHits++
		} else {
			t.Errorf(
				"case %d (%q): vector miss top-1 kind=%q tags=[%s] score=%.3f want kinds=%v tags=%v",
				i,
				c.Query,
				top.p.Kind,
				strings.Join(top.p.Tags, ","),
				top.score,
				c.ExpectKinds,
				c.ExpectTags,
			)
		}
	}
	t.Logf("paraphrase: dict-only hits %d/%d (want 0), vectors hit %d/%d",
		dictHits, len(payload.Cases), vecHits, len(payload.Cases))
	if dictHits != 0 {
		t.Fatalf("paraphrase set must fail dict-only, but %d cases hit", dictHits)
	}
	if vecHits != len(payload.Cases) {
		t.Fatalf("vectors hit %d/%d paraphrase cases, want all", vecHits, len(payload.Cases))
	}
}

// TestVibeGoldenWithVectors runs the main golden set through the hybrid
// blend to prove vectors do not regress rule behavior. Same infra gate as
// TestVibeParaphraseVectors.
func TestVibeGoldenWithVectors(t *testing.T) {
	t.Parallel()
	st, products, emb := vectorInfra(t)
	ctx := context.Background()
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
	hits := 0
	for i, c := range payload.Cases {
		words, vc := vibeParseQuery(c.Query)
		vecScores := vecScoresFor(t, ctx, emb, st, c.Query)
		ranked := rankRecommendations(
			products,
			words,
			c.OccasionTags,
			c.PreferredKinds,
			0,
			3,
			vc,
			vecScores,
		)
		if len(ranked) == 0 {
			t.Errorf("case %d (%q): no recommendations", i, c.Query)

			continue
		}
		if vibeGoldenHit(ranked[0].p, c) {
			hits++
		} else {
			topTags := strings.Join(ranked[0].p.Tags, ",")
			t.Errorf(
				"case %d (%q): vector miss top-1 kind=%q tags=[%s] score=%.3f want kinds=%v tags=%v",
				i,
				c.Query,
				ranked[0].p.Kind,
				topTags,
				ranked[0].score,
				c.ExpectKinds,
				c.ExpectTags,
			)
		}
	}
	rate := float64(hits) / float64(len(payload.Cases))
	t.Logf(
		"vibe golden WITH vectors hit-rate: %d/%d = %.3f (bar %.2f)",
		hits,
		len(payload.Cases),
		rate,
		minVibeGoldenHitRate,
	)
	if rate < minVibeGoldenHitRate {
		t.Fatalf("golden with vectors hit-rate %.3f below bar %.2f", rate, minVibeGoldenHitRate)
	}
}

func createThrowawayDB(ctx context.Context, t *testing.T, dsn, dbName string) error {
	t.Helper()
	u, err := url.Parse(dsn)
	if err != nil {
		return err
	}
	adminURL := *u
	adminURL.Path = "/postgres"
	admin, err := pgxpool.New(ctx, adminURL.String())
	if err != nil {
		return err
	}
	defer admin.Close()
	err = admin.Ping(ctx)
	if err != nil {
		return err
	}
	_, err = admin.Exec(ctx, `CREATE DATABASE "`+dbName+`"`)

	return err
}

func dropThrowawayDB(ctx context.Context, dsn, dbName string) {
	u, err := url.Parse(dsn)
	if err != nil {
		return
	}
	adminURL := *u
	adminURL.Path = "/postgres"
	admin, err := pgxpool.New(ctx, adminURL.String())
	if err != nil {
		return
	}
	defer admin.Close()
	_, _ = admin.Exec(ctx, `DROP DATABASE IF EXISTS "`+dbName+`" WITH (FORCE)`)
}

func withDB(dsn, dbName string) string {
	u, err := url.Parse(dsn)
	if err != nil {
		return dsn
	}
	u.Path = "/" + dbName

	return u.String()
}

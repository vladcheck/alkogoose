package gateway

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/db"
	"github.com/vladcheck/alkogoose/internal/store"
)

// fakeEmbedder returns deterministic one-hot vectors (dim 384 like prod).
type fakeEmbedder struct{}

func (fakeEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		v := make([]float32, 384)
		v[i%384] = 1
		out[i] = v
	}

	return out, nil
}

func ensureTestDB(t *testing.T) *store.Postgres {
	t.Helper()
	if os.Getenv("VIBE_PGVECTOR_TEST") != "1" {
		t.Skip("VIBE_PGVECTOR_TEST != 1: needs pgvector")
	}
	ctx := context.Background()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://alkogoose@localhost:5433/alkogoose?sslmode=disable"
	}
	dbName := fmt.Sprintf("pgvec_ensure_%d_%d", os.Getpid(), time.Now().UTC().UnixNano())
	err := createThrowawayDB(ctx, t, dsn, dbName)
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

	return st
}

func TestEnsureVibeIndexedBackfillsEmptyTable(t *testing.T) {
	t.Parallel()
	st := ensureTestDB(t)
	ctx := context.Background()
	srv := newTestServer()
	srv.Store = st
	srv.VibeEmbedder = fakeEmbedder{}
	n, err := srv.EnsureVibeIndexed(ctx, 1, time.Millisecond)
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	products, _ := st.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 1, 1000)
	if n != len(products) || n == 0 {
		t.Fatalf("ensure indexed %d, catalog has %d", n, len(products))
	}
	count, err := st.CountProductEmbeddings(ctx)
	if err != nil || count != n {
		t.Fatalf("count after ensure = %d, err = %v", count, err)
	}
	again, err := srv.EnsureVibeIndexed(ctx, 1, time.Millisecond)
	if err != nil || again != 0 {
		t.Fatalf("second ensure = (%d, %v), want (0, nil)", again, err)
	}
}

func TestEnsureVibeIndexedSkipsWithoutInfra(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	mem := store.NewMemory()
	srv := newTestServer()
	srv.Store = mem
	srv.VibeEmbedder = nil
	n, err := srv.EnsureVibeIndexed(ctx, 1, time.Millisecond)
	if n != 0 || err != nil {
		t.Fatalf("nil embedder = (%d, %v), want (0, nil)", n, err)
	}
	srv.VibeEmbedder = fakeEmbedder{}
	n, err = srv.EnsureVibeIndexed(ctx, 1, time.Millisecond)
	if n != 0 || err != nil {
		t.Fatalf("memory store = (%d, %v), want (0, nil)", n, err)
	}
}

// flakyEmbedder fails the first Embed call (TEI still booting), then works.
type flakyEmbedder struct {
	calls int
	fake  fakeEmbedder
}

var errFakeTEIDown = errors.New("fake TEI down")

func (f *flakyEmbedder) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	f.calls++
	if f.calls == 1 {
		return nil, errFakeTEIDown
	}

	return f.fake.Embed(ctx, texts)
}

func TestEnsureVibeIndexedRetriesTransientFailure(t *testing.T) {
	t.Parallel()
	st := ensureTestDB(t)
	ctx := context.Background()
	srv := newTestServer()
	srv.Store = st
	flaky := &flakyEmbedder{calls: 0, fake: fakeEmbedder{}}
	srv.VibeEmbedder = flaky
	n, err := srv.EnsureVibeIndexed(ctx, 3, time.Millisecond)
	if err != nil || n == 0 {
		t.Fatalf("ensure after retry = (%d, %v), want (>0, nil)", n, err)
	}
	if flaky.calls < 2 {
		t.Fatalf("embed calls = %d, want >1 (fail once, then reindex in batches)", flaky.calls)
	}
}

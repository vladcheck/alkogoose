package vibe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestBlendScoresWeights(t *testing.T) {
	t.Parallel()
	// Rules lead, vectors refine: a maxed-out rule hit without any vector
	// signal outranks a pure vector hit, so loanword/name matches in the
	// dictionary survive cross-script vector noise.
	if got := BlendScores(0, 1.2); got != 0.6+0.2 {
		t.Fatalf("dict-only max = %v, want 0.8", got)
	}
	if got := BlendScores(1, 0); got != 0.2+0.2 {
		t.Fatalf("vec-only = %v, want 0.4", got)
	}
	if got := BlendScores(1, 1.2); got != 1.0 {
		t.Fatalf("both max = %v, want 1.0", got)
	}
	// Inputs clamp instead of exploding.
	if got := BlendScores(2, 99); got != 1.0 {
		t.Fatalf("clamped = %v, want 1.0", got)
	}
	if got := BlendScores(-1, -5); got != 0.2 {
		t.Fatalf("floored = %v, want 0.2", got)
	}
}

func TestCosineSim(t *testing.T) {
	t.Parallel()
	if got := CosineSim(0); got != 1 {
		t.Fatalf("dist 0 -> %v, want 1", got)
	}
	if got := CosineSim(0.25); got != 0.75 {
		t.Fatalf("dist 0.25 -> %v, want 0.75", got)
	}
	if got := CosineSim(3); got != 0 {
		t.Fatalf("dist 3 -> %v, want 0", got)
	}
}

func TestEmbeddingTextDeterministic(t *testing.T) {
	t.Parallel()
	p := vibeTestProduct("p1", "Dry Red")
	p.Description = "dry red"
	p.Kind = "wine"
	p.Tags = []string{"dry", "red"}
	a, b := EmbeddingText(p), EmbeddingText(p)
	if a == "" || a != b {
		t.Fatalf("text must be stable and non-empty, got %q", a)
	}
	for _, want := range []string{"Dry Red", "wine", "dry"} {
		if !strings.Contains(a, want) {
			t.Fatalf("text %q must contain %q", a, want)
		}
	}
}

func fakeTEI(t *testing.T, dim int) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Inputs []string `json:"inputs"`
		}
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)

			return
		}
		vecs := make([][]float32, 0, len(body.Inputs))
		for i := range body.Inputs {
			v := make([]float32, dim)
			v[i%dim] = 1
			vecs = append(vecs, v)
		}
		_ = json.NewEncoder(w).Encode(vecs)
	}))
}

func TestTEIEmbedBatch(t *testing.T) {
	t.Parallel()
	srv := fakeTEI(t, 8)
	defer srv.Close()
	emb := NewTEI(srv.URL)
	vecs, err := emb.Embed(context.Background(), []string{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	if len(vecs) != 3 || len(vecs[0]) != 8 {
		t.Fatalf("shapes = %d x %d, want 3 x 8", len(vecs), len(vecs[0]))
	}
	if vecs[1][1] != 1 || vecs[1][0] != 0 {
		t.Fatalf("vectors misaligned: %+v", vecs[1])
	}
}

func TestTEIEmbedError(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	defer srv.Close()
	_, err := NewTEI(srv.URL).Embed(context.Background(), []string{"a"})
	if err == nil {
		t.Fatal("want error on 503")
	}
}

type fakeEmbeddingStore struct {
	upserts map[string][]float32
}

func (f *fakeEmbeddingStore) UpsertProductEmbedding(
	_ context.Context,
	id string,
	vec []float32,
) error {
	if f.upserts == nil {
		f.upserts = map[string][]float32{}
	}
	f.upserts[id] = vec

	return nil
}

func (f *fakeEmbeddingStore) SimilarProducts(
	_ context.Context,
	_ []float32,
	_ int,
) ([]store.ProductDistance, error) {
	return nil, nil
}

func (f *fakeEmbeddingStore) CountProductEmbeddings(_ context.Context) (int, error) {
	return len(f.upserts), nil
}

func (f *fakeEmbeddingStore) ProductByID(id string) (store.Product, error) {
	return vibeTestProduct(id, ""), nil
}

type fakeCatalog struct {
	products []store.Product
}

func (f *fakeCatalog) ListProducts(
	_ store.ProductFilter,
	page, pageSize int,
) ([]store.Product, int) {
	start := (page - 1) * pageSize
	if start >= len(f.products) {
		return nil, len(f.products)
	}
	end := min(start+pageSize, len(f.products))

	return f.products[start:end], len(f.products)
}

// vibeTestProduct builds a fully-specified catalog row for tests.
func vibeTestProduct(id, name string) store.Product {
	return store.Product{
		ID: id, SKU: "SKU-" + id, Name: name, Description: "",
		Kind: "wine", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 0,
		PriceMinor: 1000, Currency: "RUB", Tags: nil,
		PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	}
}

func newFakeEmbeddingStore() *fakeEmbeddingStore {
	return &fakeEmbeddingStore{upserts: map[string][]float32{}}
}

func TestReindexCatalogBatches(t *testing.T) {
	t.Parallel()
	srv := fakeTEI(t, 4)
	defer srv.Close()
	cat := &fakeCatalog{products: []store.Product{
		vibeTestProduct("p1", "A"), vibeTestProduct("p2", "B"), vibeTestProduct("p3", "C"),
		vibeTestProduct("p4", "D"), vibeTestProduct("p5", "E"),
	}}
	st := newFakeEmbeddingStore()
	n, err := ReindexCatalog(context.Background(), NewTEI(srv.URL), cat, st, 2)
	if err != nil {
		t.Fatal(err)
	}
	if n != 5 || len(st.upserts) != 5 {
		t.Fatalf("indexed=%d upserts=%d, want 5/5", n, len(st.upserts))
	}
	if len(st.upserts["p3"]) != 4 {
		t.Fatalf("dim = %d, want 4", len(st.upserts["p3"]))
	}
}

func TestReindexProductValidation(t *testing.T) {
	t.Parallel()
	err := ReindexProduct(
		context.Background(),
		nil,
		newFakeEmbeddingStore(),
		vibeTestProduct("x", ""),
	)
	if err == nil {
		t.Fatal("want error without embedder")
	}
}

func TestRefreshProductNoopWithoutEmbedder(t *testing.T) {
	t.Parallel()
	err := RefreshProduct(context.Background(), nil, newFakeEmbeddingStore(), "x")
	if err != nil {
		t.Fatalf("nil embedder must no-op, got %v", err)
	}
}

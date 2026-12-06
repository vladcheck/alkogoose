package store_test

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestPostgresStrengthEvidence(t *testing.T) {
	t.Parallel()
	st := newTestPostgres(t)
	for _, tc := range []struct {
		name      string
		product   store.Product
		low, high int
		known     bool
	}{
		{"unknown", store.Product{}, 0, 0, false},
		{"zero", store.Product{AbvMode: "exact", NonAlcoholic: true}, 0, 0, true},
		{"trace", store.Product{AbvMode: "max", AbvBp: 3, NonAlcoholic: true}, 0, 3, true},
		{"legacy", store.Product{AbvBp: 500}, 500, 500, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := tc.product
			p.SKU = tc.name
			p.Name = tc.name
			p.Kind = "beer"
			p.PriceMinor = 100
			p.Currency = "RUB"
			p.InStock = true
			created, err := st.CreateProduct(p)
			if err != nil {
				t.Fatal(err)
			}
			got, err := st.UpdateProduct(created.ID, func(p *store.Product) { p.Name = "patched" })
			if err != nil {
				t.Fatal(err)
			}
			low, high, known := got.StrengthInterval()
			if low != tc.low || high != tc.high || known != tc.known {
				t.Fatalf("got %d %d %v", low, high, known)
			}
		})
	}
	_, err := st.CreateProduct(
		store.Product{SKU: "invalid", AbvMode: "max", AbvBp: 51, NonAlcoholic: true},
	)
	if err == nil {
		t.Fatal("accepted invalid classification")
	}
}

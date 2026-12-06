package store

import "testing"

func TestStrengthEvidence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		product   Product
		low, high int
		known     bool
	}{
		{"legacy unknown", Product{}, 0, 0, false},
		{"legacy positive", Product{AbvBp: 500}, 500, 500, true},
		{"exact zero", Product{AbvMode: "exact"}, 0, 0, true},
		{"maximum trace", Product{AbvMode: "max", AbvBp: 3}, 0, 3, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			low, high, known := tc.product.StrengthInterval()
			if low != tc.low || high != tc.high || known != tc.known {
				t.Fatalf("got %d, %d, %v", low, high, known)
			}
		})
	}
}

func TestMemoryStrengthValidation(t *testing.T) {
	t.Parallel()
	m := NewMemory()
	p, err := m.CreateProduct(Product{SKU: "evidence", AbvBp: 500})
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.UpdateProduct(
		p.ID,
		func(p *Product) { p.AbvMode = "max"; p.AbvBp = 3; p.NonAlcoholic = true },
	)
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.UpdateProduct(p.ID, func(p *Product) { p.AbvBp = 51 })
	if err == nil {
		t.Fatal("accepted non-alcoholic classification above policy limit")
	}
	got, err := m.ProductByID(p.ID)
	if err != nil || got.AbvBp != 3 || got.AbvMode != "max" {
		t.Fatalf("invalid update changed product: %+v, %v", got, err)
	}
	_, err = m.CreateProduct(Product{SKU: "bad", AbvMode: "invalid"})
	if err == nil {
		t.Fatal("accepted invalid mode")
	}
}

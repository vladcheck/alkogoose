package gateway

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibeBoundsBehavior(t *testing.T) {
	t.Parallel()
	tests := []struct {
		text    string
		yes, no store.Product
		issue   bool
	}{
		{
			"саке до 100 ₽",
			store.Product{PriceMinor: 10000},
			store.Product{PriceMinor: 10001},
			false,
		},
		{
			"до 1,5 тыс. ₽",
			store.Product{PriceMinor: 150000},
			store.Product{PriceMinor: 150001},
			false,
		},
		{
			"от 800 до 1 500 ₽",
			store.Product{PriceMinor: 80000},
			store.Product{PriceMinor: 79999},
			false,
		},
		{"не крепче 5,5%", store.Product{AbvBp: 550}, store.Product{AbvBp: 0}, false},
		{"от 4 до 6%", store.Product{AbvBp: 400}, store.Product{AbvBp: 601}, false},
		{
			"2018 года за 2 000 ₽",
			store.Product{VintageYear: 2018, PriceMinor: 200000},
			store.Product{VintageYear: 2019},
			false,
		},
		{"800–1500 ₽", store.Product{PriceMinor: 150000}, store.Product{PriceMinor: 150001}, false},
		{"4–6%", store.Product{AbvBp: 600}, store.Product{AbvBp: 601}, false},
		{
			"только 0,0%",
			store.Product{AbvMode: "exact"},
			store.Product{AbvMode: "max", AbvBp: 3},
			false,
		},
		{"от 0 до 5%", store.Product{AbvMode: "max", AbvBp: 3}, store.Product{}, false},
		{text: "от 20% до 10%", issue: true},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()
			_, b := parseVibeBounds(tt.text)
			if (b.issue() != "") != tt.issue {
				t.Fatalf("issue: %q", b.issue())
			}
			if !tt.issue && (!b.matches(tt.yes) || b.matches(tt.no)) {
				t.Fatal("wrong match")
			}
		})
	}
}

func TestVibeBoundsBoundaries(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		text    string
		yes, no store.Product
	}{
		{"дешевле 100 ₽", store.Product{PriceMinor: 9999}, store.Product{PriceMinor: 10000}},
		{"не дороже 100 ₽", store.Product{PriceMinor: 10000}, store.Product{PriceMinor: 10001}},
		{"крепче 5%", store.Product{AbvBp: 501}, store.Product{AbvBp: 500}},
		{"от 4% до 6%", store.Product{AbvBp: 600}, store.Product{AbvBp: 399}},
	} {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()
			_, b := parseVibeBounds(tt.text)
			if b.issue() != "" || !b.matches(tt.yes) || b.matches(tt.no) {
				t.Fatalf("bounds: %+v", b)
			}
		})
	}
	for _, text := range []string{"101%", "от 20% до 10%"} {
		_, b := parseVibeBounds(text)
		if b.issue() == "" {
			t.Errorf("%q: missing issue", text)
		}
	}
	remaining, b := parseVibeBounds("саке, до 100 ₽!")
	if remaining != "саке, !" || b.issue() != "" {
		t.Fatalf("remaining %q, issue %q", remaining, b.issue())
	}
}

func TestVibeBoundsPunctuationAndInvalidValues(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		text, remaining string
		issue           bool
	}{
		{"саке до 100, потом", "саке , потом", false},
		{"до 100 и вино", " и вино", false},
		{"до 100 и вино", " и вино", false},
		{"от 4% до 6%!", "!", false},
		{"крепче 100%", "", true},
		{"дешевле 0 ₽", "", true},
		{"до -100 ₽", "", true},
		{"до 1.5 ₽.", ".", false},
		{"саке до 100 мл", "саке до 100 мл", false},
		{"вино 2018 года, сухое", "вино , сухое", false},
		{"до 10% и от 20%", " и ", true},
	} {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()
			remaining, bounds := parseVibeBounds(tt.text)
			if remaining != tt.remaining || (bounds.issue() != "") != tt.issue {
				t.Fatalf("remaining = %q, issue = %q", remaining, bounds.issue())
			}
		})
	}
}

func TestVibeBoundsStrengthSynonyms(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		op      string
		yes, no int
	}{
		{"не более", 500, 501},
		{"не больше", 500, 501},
		{"не выше", 500, 501},
		{"максимум", 500, 501},
		{"слабее", 500, 501},
		{"не меньше", 500, 499},
		{"не менее", 500, 499},
	} {
		t.Run(tt.op, func(t *testing.T) {
			t.Parallel()
			remaining, bounds := parseVibeBounds("пиво крепостью " + tt.op + " 5%!")
			if remaining != "пиво крепостью !" || bounds.issue() != "" ||
				!bounds.matches(
					store.Product{AbvBp: tt.yes},
				) || bounds.matches(store.Product{AbvBp: tt.no}) {
				t.Fatalf("remaining = %q, bounds = %+v", remaining, bounds)
			}
		})
	}
}

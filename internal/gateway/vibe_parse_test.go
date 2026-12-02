package gateway

import (
	"slices"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibeParsePrice(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query string
		want  int64
	}{
		{"вино до 1000 рублей", 100000},
		{"темное пиво до 500 рублей", 50000},
		{"вино до 500₽", 50000},
		{"что-нибудь до 2000", 200000},
		{"бюджет 1500 рублей", 150000},
		{"не дороже 3000 рублей", 300000},
		{"дешевле 800", 80000},
		{"вино 1000 рублей", 100000},
	}
	for _, c := range cases {
		words, vc := vibeParseQuery(c.query)
		if vc.MaxPrice != c.want {
			t.Fatalf("query %q: maxPrice=%d, want %d", c.query, vc.MaxPrice, c.want)
		}
		for _, w := range words {
			switch w {
			case "1000",
				"500",
				"2000",
				"1500",
				"800",
				"3000",
				"рублей",
				"руб",
				"бюджет",
				"дороже",
				"дешевле":
				t.Fatalf("query %q: constraint token %q leaked into words %v", c.query, w, words)
			}
		}
	}
}

func TestVibeParseVintage(t *testing.T) {
	t.Parallel()
	words, vc := vibeParseQuery("бордо 2015")
	if vc.Vintage != 2015 {
		t.Fatalf("vintage=%d, want 2015", vc.Vintage)
	}
	if vc.MaxPrice != 0 {
		t.Fatalf("year must not parse as price: maxPrice=%d", vc.MaxPrice)
	}
	if slices.Contains(words, "2015") {
		t.Fatalf("year leaked into words %v", words)
	}
	if _, vc := vibeParseQuery("сухое красное"); vc.Vintage != 0 {
		t.Fatalf("vintage=%d, want 0", vc.Vintage)
	}
}

func TestVibeParseAbv(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query string
		want  int
	}{
		{"виски крепче 40", 4000},
		{"что-нибудь крепкое 40 градусов", 4000},
		{"покрепче 45%", 4500},
		{"настойка 40°", 4000},
	}
	for _, c := range cases {
		_, vc := vibeParseQuery(c.query)
		if vc.MinAbv != c.want {
			t.Fatalf("query %q: minAbv=%d, want %d", c.query, vc.MinAbv, c.want)
		}
	}
	if _, vc := vibeParseQuery("легкое пиво"); vc.MinAbv != 0 {
		t.Fatalf("minAbv=%d, want 0", vc.MinAbv)
	}
}

func TestVibeParseNegation(t *testing.T) {
	t.Parallel()
	words, vc := vibeParseQuery("не сладкое а сухое")
	for _, w := range words {
		if w == "сладкое" {
			t.Fatalf("negated word leaked into words %v", words)
		}
	}
	for _, want := range []string{"sweet", "dessert"} {
		if !slices.Contains(vc.Excluded, want) {
			t.Fatalf("excluded=%v, want %q", vc.Excluded, want)
		}
	}
	if !slices.Contains(words, "сухое") {
		t.Fatalf("words=%v, want сухое kept", words)
	}
}

func TestVibeNegationPenalty(t *testing.T) {
	t.Parallel()
	sweet := vibeTestProduct("liqueur", "Sweet", "", []string{"sweet", "dessert"})
	dry := vibeTestProduct("cider", "Dry", "", []string{"dry"})
	words, vc := vibeParseQuery("сухое не сладкое")
	an := vibeAnalyzeWords(words)
	sDry, _ := scoreRecommendProduct(dry, an, nil, vc)
	sSweet, _ := scoreRecommendProduct(sweet, an, nil, vc)
	if !(sDry > sSweet) {
		t.Fatalf("negation failed: dry=%v sweet=%v", sDry, sSweet)
	}
	if sSweet != 0 {
		t.Fatalf("excluded-only product must floor at 0, got %v", sSweet)
	}
}

func TestVibeFuzzyTypo(t *testing.T) {
	t.Parallel()
	an := vibeAnalyzeWords(vibeTokenize("краснное сухое"))
	found := false
	for _, w := range an.words {
		if w.word == "краснное" && slices.Contains(w.tags, "red") {
			found = true
		}
	}
	if !found {
		t.Fatalf("краснное did not expand to red: %+v", an.words)
	}
	an = vibeAnalyzeWords(vibeTokenize("шампанкое"))
	if !slices.Contains(an.kinds, "champagne") {
		t.Fatalf("шампанкое did not imply champagne: %+v", an)
	}
	an = vibeAnalyzeWords(vibeTokenize("пиво"))
	if slices.Contains(an.kinds, "wine") || !slices.Contains(an.kinds, "beer") {
		t.Fatalf("пиво conflated: %+v", an.kinds)
	}
	an = vibeAnalyzeWords(vibeTokenize("вино"))
	if slices.Contains(an.kinds, "beer") || !slices.Contains(an.kinds, "wine") {
		t.Fatalf("вино conflated: %+v", an.kinds)
	}
}

func TestVibePriceFilterRank(t *testing.T) {
	t.Parallel()
	pricey := vibeTestProduct("wine", "X", "", []string{"dry", "red"})
	pricey.PriceMinor = 500000
	cheap := vibeTestProduct("wine", "Y", "", []string{"dry"})
	cheap.PriceMinor = 50000
	words, vc := vibeParseQuery("сухое красное до 1000 рублей")
	ranked := rankRecommendations([]store.Product{pricey, cheap}, words, nil, nil, 0, 10, vc, nil)
	if len(ranked) != 1 || ranked[0].p.Name != "Y" {
		t.Fatalf("price cap must exclude the expensive match: %+v", ranked)
	}
	unfiltered := rankRecommendations(
		[]store.Product{pricey, cheap},
		words,
		nil,
		nil,
		0,
		10,
		vibeNoConstraints(),
		nil,
	)
	if len(unfiltered) != 2 || unfiltered[0].p.Name != "X" {
		t.Fatalf("without cap the richer match must win: %+v", unfiltered)
	}
}

func TestVibeAbvUnknownPasses(t *testing.T) {
	t.Parallel()
	unknown := vibeTestProduct("beer", "U", "", []string{"light"})
	words, vc := vibeParseQuery("легкое крепче 40")
	if vc.MinAbv != 4000 {
		t.Fatalf("minAbv=%d, want 4000", vc.MinAbv)
	}
	ranked := rankRecommendations([]store.Product{unknown}, words, nil, nil, 0, 10, vc, nil)
	if len(ranked) != 1 {
		t.Fatal("products with unknown ABV must pass the ABV filter (honest skip)")
	}
	weak := vibeTestProduct("beer", "W", "", []string{"light"})
	weak.AbvBp = 500
	ranked = rankRecommendations([]store.Product{weak}, words, nil, nil, 0, 10, vc, nil)
	if len(ranked) != 0 {
		t.Fatalf("known-weak ABV must be filtered, got %+v", ranked)
	}
}

func TestVibeVintageBonus(t *testing.T) {
	t.Parallel()
	old := vibeTestProduct("wine", "A", "", []string{"dry"})
	old.VintageYear = 2015
	newer := vibeTestProduct("wine", "B", "", []string{"dry"})
	newer.VintageYear = 2020
	words, vc := vibeParseQuery("сухое 2020")
	an := vibeAnalyzeWords(words)
	sOld, _ := scoreRecommendProduct(old, an, nil, vc)
	sNew, _ := scoreRecommendProduct(newer, an, nil, vc)
	if !(sNew > sOld) {
		t.Fatalf("vintage match must win: new=%v old=%v", sNew, sOld)
	}
	// Without a year in the query there is no bonus: honest skip.
	plain, vcPlain := vibeParseQuery("сухое")
	anPlain := vibeAnalyzeWords(plain)
	pOld, _ := scoreRecommendProduct(old, anPlain, nil, vcPlain)
	pNew, _ := scoreRecommendProduct(newer, anPlain, nil, vcPlain)
	if pOld != pNew {
		t.Fatalf("no year = no bonus: %v vs %v", pOld, pNew)
	}
	if !strings.Contains(strings.Join(old.Tags, " "), "dry") {
		t.Fatal("unreachable")
	}
}

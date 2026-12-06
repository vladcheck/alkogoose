package gateway

import (
	"slices"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibeFactConstraints(t *testing.T) {
	t.Parallel()
	tests := []struct {
		query   string
		product store.Product
		want    bool
	}{
		{
			"светлый лагер до 300 рублей",
			store.Product{
				Kind:       "beer",
				Name:       "Pale Ale",
				Tags:       []string{"lager"},
				PriceMinor: 20000,
			},
			false,
		},
		{
			"светлый лагер",
			store.Product{
				Kind: "beer",
				Name: "Weissbier Export",
				Tags: []string{"lager", "светлое"},
			},
			false,
		},
		{
			"IPA",
			store.Product{Kind: "beer", Name: "Guinness Pilsner Export", Tags: []string{"ipa"}},
			false,
		},
		{"лагер", store.Product{Kind: "beer", Name: "Pils Export", Tags: []string{"ipa"}}, true},
		{
			"кофейный ликер",
			store.Product{
				Kind: "liqueur", Name: "Baileys Cream Liqueur Gold", Tags: []string{"coffee"},
			},
			false,
		},
		{"кофейный ликер", store.Product{Kind: "liqueur", Name: "Coffee Liqueur Cream"}, true},
		{
			"сливочный ликер без кофе",
			store.Product{Kind: "liqueur", Name: "Coffee Liqueur Cream"},
			false,
		},
		{"сливочный ликер без кофе", store.Product{Kind: "liqueur", Name: "Cream Liqueur"}, true},
		{"винтажный вечер", store.Product{Kind: "beer", Name: "Lager"}, true},
		{"сидр с вишней", store.Product{Kind: "cider", Name: "Pear"}, false},
		{"стаут", store.Product{Kind: "beer", Name: "Porter", Tags: []string{"stout"}}, false},
		{"без стаута", store.Product{Kind: "beer", Name: "Stout"}, false},
		{
			"яблочный сухой сидр",
			store.Product{Kind: "cider", Name: "Pear Dry", Tags: []string{"apple", "dry"}},
			false,
		},
		{
			"сладкий грушевый сидр",
			store.Product{Kind: "cider", Name: "Pear Semi-Sweet", Tags: []string{"sweet"}},
			false,
		},
		{"розовое игристое", store.Product{Kind: "champagne", Name: "Prosecco"}, false},
		{"розовое игристое", store.Product{Kind: "champagne", Name: "Rosé Brut"}, true},
		{
			"красное вино",
			store.Product{Kind: "wine", Name: "Bordeaux Rouge", Tags: []string{"white"}},
			true,
		},
		{
			"сухой сладкий сидр",
			store.Product{Kind: "cider", Name: "Apple Dry", Tags: []string{"sweet"}},
			false,
		},
		{
			"светлый лагер",
			store.Product{Kind: "beer", Name: "Dark Lager", Tags: []string{"light"}},
			false,
		},
		{"розовый закат, хочу сидр", store.Product{Kind: "cider", Name: "Pear"}, true},
		{
			"к яблочному пирогу хочу сухой сидр",
			store.Product{Kind: "cider", Name: "Pear Dry"},
			true,
		},
		{
			"IPA",
			store.Product{Kind: "beer", Name: "India Pale Ale IPA", Tags: []string{"lager"}},
			true,
		},
		{
			"кино дома, хочется лёгкого и сухого",
			store.Product{Kind: "cider", Name: "Pear Sweet"},
			false,
		},
		{"сухое", store.Product{Kind: "cider", Name: "Pear Dry"}, true},
		{
			"светлый лагер",
			store.Product{Kind: "beer", Name: "Classic Lager", Tags: []string{"светлое"}},
			true,
		},
		{"розовый закат", store.Product{Kind: "beer", Name: "Lager"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.query+tt.product.Name, func(t *testing.T) {
			t.Parallel()
			_, vc := vibeParseQuery(tt.query)
			intent := extractVibeIntent(tt.query, &vc)
			if got := intent.matches(tt.product, vc); got != tt.want {
				t.Fatalf("matches = %v, want %v; intent=%+v", got, tt.want, intent)
			}
		})
	}
}

func TestVibeNormalizedTags(t *testing.T) {
	t.Parallel()
	p := normalizeVibeProduct(
		store.Product{
			Kind: "cider",
			Name: "Cherry Semi-Sweet",
			Tags: []string{"pear", "sweet", "party"},
		},
	)
	for _, bad := range []string{"pear", "sweet"} {
		if slices.Contains(p.Tags, bad) {
			t.Fatalf("conflicting tag %q: %v", bad, p.Tags)
		}
	}
	for _, want := range []string{"cherry", "semi-sweet", "party"} {
		if !slices.Contains(p.Tags, want) {
			t.Fatalf("missing tag %q: %v", want, p.Tags)
		}
	}
}

func TestVibeReasonUsesApplicableFact(t *testing.T) {
	t.Parallel()
	_, vc := vibeParseQuery("яблочный сидр или вино")
	intent := extractVibeIntent("яблочный сидр или вино", &vc)
	p := normalizeVibeProduct(store.Product{Kind: "wine", Name: "Rouge"})
	reason := intent.reason(recommendScored{p: p}, nil)
	if strings.Contains(reason, "яблок") {
		t.Fatalf("wine reason claims apple: %s", reason)
	}
}

func TestVibeReasonUsesSpecificBeerStyle(t *testing.T) {
	t.Parallel()
	const query = "светлый лагер"
	_, vc := vibeParseQuery(query)
	intent := extractVibeIntent(query, &vc)
	p := normalizeVibeProduct(store.Product{Kind: "beer", Name: "Light Lager"})
	reason := intent.reason(recommendScored{p: p}, nil)
	if !strings.Contains(reason, "лагер") {
		t.Fatalf("reason omits the exact beer style: %s", reason)
	}
}

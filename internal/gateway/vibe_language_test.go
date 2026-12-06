package gateway

import (
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestParseVibeLanguage(t *testing.T) {
	t.Parallel()
	beer := store.Product{Kind: vibeBeer, Name: "светлое пиво"}
	dark := store.Product{Kind: vibeBeer, Name: "тёмное пиво"}
	wine := store.Product{Kind: vibeWine, Name: "сухое вино"}
	sweetWine := store.Product{Kind: vibeWine, Name: "сладкое вино"}
	cider := store.Product{Kind: vibeCider, Name: "сладкий сидр"}
	dryCider := store.Product{Kind: vibeCider, Name: "сухой сидр"}
	liqueur := store.Product{Kind: vibeLiqueur, Name: "ликёр"}
	cream := store.Product{Kind: vibeLiqueur, Name: "сливочный ликёр"}
	coffee := store.Product{Kind: vibeLiqueur, Name: "кофейный ликёр"}
	cases := []struct {
		name, query string
		yes, no     []store.Product
		issue       bool
	}{
		{"exclusion", "без ликёра", []store.Product{beer}, []store.Product{liqueur}, false},
		{"uppercase yo", "БЕЗ ЛИКЁРА!!!", []store.Product{beer}, []store.Product{liqueur}, false},
		{"dislike verb", "ненавижу ликер", []store.Product{beer}, []store.Product{liqueur}, false},
		{
			"dislike negation",
			"не люблю ликер",
			[]store.Product{beer},
			[]store.Product{liqueur},
			false,
		},
		{
			"positive preference",
			"люблю ликер",
			[]store.Product{liqueur},
			[]store.Product{beer},
			false,
		},
		{"unknown target", "без непонятного", nil, nil, true},
		{
			"dislike",
			"терпеть не могу ликёры",
			[]store.Product{beer},
			[]store.Product{liqueur},
			false,
		},
		{
			"postposed",
			"Ликёр я не переношу",
			[]store.Product{beer},
			[]store.Product{liqueur},
			false,
		},
		{
			"list",
			"к ужину без вина, пива и виски",
			[]store.Product{cider},
			[]store.Product{wine, beer, {Kind: vibeWhiskey, Name: "виски"}},
			false,
		},
		{"ni", "ни вина, ни пива", []store.Product{cider}, []store.Product{wine, beer}, false},
		{
			"coffee",
			"любой ликёр, только не кофейный",
			[]store.Product{cream},
			[]store.Product{coffee, beer},
			false,
		},
		{
			"beer",
			"не люблю тёмное пиво, светлое можно",
			[]store.Product{beer},
			[]store.Product{dark},
			false,
		},
		{
			"qualified exclusion list",
			"без тёмного пива и вина",
			[]store.Product{beer, cider},
			[]store.Product{dark, wine},
			false,
		},
		{
			"or",
			"сухое вино или сладкий сидр",
			[]store.Product{wine, cider},
			[]store.Product{sweetWine, dryCider},
			false,
		},
		{
			"correction",
			"хочу пиво… хотя нет, лучше сидр",
			[]store.Product{cider},
			[]store.Product{beer},
			false,
		},
		{
			"gift",
			"я не люблю ликёры, но в подарок нужен сливочный",
			[]store.Product{cream},
			[]store.Product{coffee, beer},
			false,
		},
		{
			"gift cider",
			"не люблю сидр, но в подарок нужен яблочный",
			[]store.Product{{Kind: vibeCider, Name: "яблочный сидр"}},
			[]store.Product{dryCider, beer},
			false,
		},
		{
			"gift explicit kind",
			"не люблю ликёр, но в подарок нужно сухое вино",
			[]store.Product{wine},
			[]store.Product{cream, sweetWine},
			false,
		},
		{
			"gift word boundary",
			"не люблю ликёр, вкусно, но в подарок нужен кофейный",
			[]store.Product{coffee},
			[]store.Product{cream, beer},
			false,
		},
		{
			"permissive with exclusion",
			"я не против сидра, но без ликёра",
			[]store.Product{beer, cider},
			[]store.Product{liqueur},
			false,
		},
		{
			"permissive with requirement",
			"я не против сидра, но хочу сухое вино",
			[]store.Product{wine},
			[]store.Product{cider, sweetWine},
			false,
		},
		{"conflict", "только пиво, без пива", nil, nil, true},
		{"composition", "без молочных ингредиентов", nil, nil, true},
		{"typo", "ненавижу лкиёр", []store.Product{beer}, []store.Product{liqueur}, false},
		{
			"gin",
			"джин без виски",
			[]store.Product{{Kind: vibeSpirits, Name: "джин"}},
			[]store.Product{{Kind: vibeSpirits, Name: "виски"}},
			false,
		},
		{
			"fortified",
			"креплёное, кроме портвейна",
			[]store.Product{{Kind: vibeVermouth, Name: "вермут"}},
			[]store.Product{{Kind: vibeVermouth, Name: "портвейн"}, beer},
			false,
		},
		{
			"fortified subtype",
			"портвейн без вермута",
			[]store.Product{{Kind: vibeVermouth, Name: "портвейн"}},
			[]store.Product{{Kind: vibeVermouth, Name: "вермут"}},
			false,
		},
		{
			"both",
			"не только вино, но и сидр",
			[]store.Product{wine, cider},
			[]store.Product{beer},
			false,
		},
		{"preference", "я не против сидра", []store.Product{beer, cider}, nil, false},
		{
			"metaphor",
			"розовый закат, хотелось бы чего-нибудь лёгкого",
			[]store.Product{wine, beer},
			nil,
			false,
		},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, intent, vc, issue := parseVibeLanguage(tt.query)
			if (issue != "") != tt.issue {
				t.Fatalf("issue = %q", issue)
			}
			for _, p := range tt.yes {
				if !intent.matches(p, vc) {
					t.Errorf("rejected %+v; intent %+v", p, intent)
				}
			}
			for _, p := range tt.no {
				if intent.matches(p, vc) {
					t.Errorf("accepted %+v; intent %+v", p, intent)
				}
			}
		})
	}
}

func TestVibeLanguagePermissiveRanking(t *testing.T) {
	t.Parallel()
	words, _, _, issue := parseVibeLanguage("не против сидра, но без ликёра")
	if issue != "" {
		t.Fatal(issue)
	}
	found := false
	for _, word := range words {
		if word == "сидра" {
			found = true
		}
		if word == "ликера" {
			t.Fatal("excluded drink contributes to ranking")
		}
	}
	if !found {
		t.Fatalf("permissive drink missing from ranking words: %v", words)
	}
}

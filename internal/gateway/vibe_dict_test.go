package gateway

import (
	"slices"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibeNormalize(t *testing.T) {
	t.Parallel()
	got := vibeTokenize("Лёгкое КРАСНОЕ, сухое! для ужина")
	for _, want := range []string{"легкое", "красное", "сухое", "ужина"} {
		if !slices.Contains(got, want) {
			t.Fatalf("vibeTokenize = %q, want token %q (e->е, lowercase)", got, want)
		}
	}
	// Stop-words are dropped.
	for _, stop := range []string{"для"} {
		if slices.Contains(got, stop) {
			t.Fatalf("vibeTokenize = %q, stop-word %q must be dropped", got, stop)
		}
	}
}

func TestVibeStemRUConverges(t *testing.T) {
	t.Parallel()
	groups := [][]string{
		{"красное", "красный", "красная", "красных"},
		{"сухое", "сухая", "сухих"},
		{"белое", "белый", "белая"},
		{"сладкое", "сладкий", "сладкая"},
		{"легкое", "легкий", "легкая"},
		{"вино", "вина"},
		{"выдержанное", "выдержанный"},
	}
	for _, g := range groups {
		stem := vibeStemWord(g[0])
		for _, w := range g[1:] {
			if s := vibeStemWord(w); s != stem {
				t.Fatalf("stems diverge: %q->%q vs %q->%q", g[0], stem, w, s)
			}
		}
	}
}

func TestVibeDictCoversTaskExamples(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query string
		want  []string
	}{
		{"лёгкое", []string{"light"}},
		{"вечер с друзьями", []string{"party", "friends"}},
		{"сухое", []string{"dry"}},
		{"к мясу", []string{"red", "dinner"}},
		{"подарок", []string{"gift"}},
		{"сладкое", []string{"sweet"}},
		{"light", []string{"light"}},
		{"dry red wine", []string{"dry", "red"}},
		{"gift", []string{"gift"}},
		{"романтический вечер", []string{"evening"}},
		{"брют", []string{"brut"}},
		{"пиво", []string{}},
	}
	for _, c := range cases {
		exp := vibeExpand(c.query)
		for _, w := range c.want {
			if !slices.Contains(exp.tags, w) && !slices.Contains(exp.occasions, w) {
				t.Fatalf("query %q: want tag/occasion %q, got %+v", c.query, w, exp)
			}
		}
	}
	// "пиво" must imply the beer kind.
	if exp := vibeExpand("пиво"); !slices.Contains(exp.kinds, "beer") {
		t.Fatalf("query пиво: want kind beer, got %+v", exp)
	}
	if exp := vibeExpand("вино"); !slices.Contains(exp.kinds, "wine") {
		t.Fatalf("query вино: want kind wine, got %+v", exp)
	}
}

func TestVibeDictSize(t *testing.T) {
	t.Parallel()
	if n := len(vibeDictEntries); n < 60 {
		t.Fatalf("dictionary has %d entries, want >= 60", n)
	}
}

func TestVibeExpandRomanticRedDry(t *testing.T) {
	t.Parallel()
	exp := vibeExpand("романтический вечер красное сухое")
	for _, want := range []string{"red", "dry"} {
		if !slices.Contains(exp.tags, want) {
			t.Fatalf("want tag %q, got %+v", want, exp.tags)
		}
	}
	if len(exp.phrases) == 0 {
		t.Fatal("want matched phrases for reason, got none")
	}
}

func TestVibeScoreWeightsTagOverDescOverKind(t *testing.T) {
	t.Parallel()
	taggy := store.Product{Kind: "other", Name: "Plain", Description: "plain", Tags: []string{"dry"}}
	descy := store.Product{Kind: "other", Name: "Plain", Description: "very dry taste", Tags: []string{}}
	kindy := store.Product{Kind: "wine", Name: "Plain", Description: "plain", Tags: []string{}}
	words := vibeTokenize("сухое вино")
	sTag, _ := scoreRecommendProduct(taggy, words, nil)
	sDesc, _ := scoreRecommendProduct(descy, words, nil)
	sKind, _ := scoreRecommendProduct(kindy, words, nil)
	if !(sTag > sDesc) {
		t.Fatalf("tag hit (%v) must beat desc hit (%v)", sTag, sDesc)
	}
	if !(sDesc > sKind) {
		t.Fatalf("desc hit (%v) must beat kind-only hit (%v)", sDesc, sKind)
	}
}

func TestVibeOccasionImpliedBoost(t *testing.T) {
	t.Parallel()
	withParty := store.Product{Kind: "beer", Name: "L", Description: "", Tags: []string{"party"}}
	without := store.Product{Kind: "beer", Name: "L", Description: "", Tags: []string{"plain"}}
	words := vibeTokenize("вечер с друзьями")
	sWith, _ := scoreRecommendProduct(withParty, words, nil)
	sWithout, _ := scoreRecommendProduct(without, words, nil)
	if !(sWith > sWithout) {
		t.Fatalf("occasion-implying text must boost matching product (%v vs %v)", sWith, sWithout)
	}
}

func TestVibeReasonDeterministic(t *testing.T) {
	t.Parallel()
	p := store.Product{Kind: "wine", Name: "Dry Red", Description: "dry red", Tags: []string{"dry", "red"}}
	words := vibeTokenize("красное сухое")
	s, hits := scoreRecommendProduct(p, words, nil)
	r1 := recommendReason(recommendScored{p: p, score: s, hits: hits}, nil, nil)
	r2 := recommendReason(recommendScored{p: p, score: s, hits: hits}, nil, nil)
	if r1 != r2 || r1 == "" || r1 == "popular pick" {
		t.Fatalf("reason must be deterministic and specific, got %q / %q", r1, r2)
	}
	if !strings.Contains(r1, "dry") || !strings.Contains(r1, "red") {
		t.Fatalf("reason must name matched tags, got %q", r1)
	}
}

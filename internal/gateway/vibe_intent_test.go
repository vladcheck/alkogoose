package gateway

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

func TestVibeStrictConditions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		text    string
		product store.Product
		want    bool
	}{
		{
			"сухое вино к ужину",
			store.Product{
				Kind: "wine",
				Tags: []string{"sweet", "dinner"},
			},
			false,
		},
		{
			"сладкое вино к ужину",
			store.Product{
				Kind: "wine",
				Tags: []string{"dry", "dinner"},
			},
			false,
		},
		{
			"вино до 1 500 ₽",
			store.Product{
				Kind:       "wine",
				PriceMinor: 150001,
			},
			false,
		},
		{
			"пикник без пива",
			store.Product{
				Kind: "beer",
			},
			false,
		},
		{
			"вино до 12%",
			store.Product{
				Kind:  "wine",
				AbvBp: 1201,
			},
			false,
		},
		{
			"вино до 12%",
			store.Product{
				Kind: "wine",
			},
			false,
		},
		{
			"вино до 12%",
			store.Product{
				Kind:  "wine",
				AbvBp: 1200,
			},
			true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.text+tc.product.Kind, func(t *testing.T) {
			t.Parallel()
			_, vc := vibeParseQuery(vibeStrengthLimit.ReplaceAllString(tc.text, " "))
			v := extractVibeIntent(tc.text, &vc)
			if got := v.matches(tc.product, vc); got != tc.want {
				t.Fatalf("matches=%v constraints=%+v intent=%+v", got, vc, v)
			}
		})
	}
}

func TestVibeFortifiedRecommendations(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	for _, p := range []store.Product{
		{SKU: "port", Name: "Ruby Port", Kind: "vermouth", PriceMinor: 200000, InStock: true},
		{SKU: "vermouth", Name: "Bianco Vermouth", Kind: "vermouth", PriceMinor: 200000, InStock: true},
		{SKU: "wine", Name: "Wine", Kind: "wine", PriceMinor: 200000, InStock: true},
	} {
		st.SeedProduct(p)
	}
	s := New(st, auth.NewManager("testsecret"), "whsecret")
	for _, tc := range []struct {
		name, query string
		preferred   []string
		wantName    string
	}{
		{"unfiltered", "Портвейн не дороже 3 000 ₽", nil, "Ruby Port"},
		{"compatible", "портвейн без вермута", []string{"vermouth"}, "Ruby Port"},
		{"incompatible", "портвейн", []string{"wine"}, ""},
		{"empty range", "портвейн от 20% до 10%", nil, ""},
		{"reverse negation", "вермут без портвейна", nil, "Bianco Vermouth"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
				"vibe_text": tc.query, "preferred_kinds": tc.preferred,
			})
			var out struct {
				Items  []recItem `json:"items"`
				Status string    `json:"status"`
			}
			err := json.Unmarshal(rec.Body.Bytes(), &out)
			if err != nil {
				t.Fatal(err)
			}
			if tc.wantName == "" {
				if out.Status != "no_match" || len(out.Items) != 0 {
					t.Fatalf("expected no_match: %s", rec.Body.String())
				}

				return
			}
			if out.Status != "matched" || len(out.Items) != 1 ||
				out.Items[0].Card["name"] != tc.wantName {
				t.Fatalf("unexpected result: %s", rec.Body.String())
			}
		})
	}
}

func TestVibeUnrelatedTextReturnsRecommendations(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/vibe/recommendations",
		"",
		map[string]any{"vibe_text": "бла бла бла"}, //nolint:dupword // Exact reported input.
	)
	out := decodeRec(t, rec.Body.Bytes())
	if rec.Code != http.StatusOK || len(out.Items) != 3 {
		t.Fatalf("unexpected items: %+v", out.Items)
	}
}

func TestVibeStrengthPhrases(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"напиток крепостью не более 5%", "напиток до 5%", "напиток не выше 5%", "напиток максимум 5%"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			_, vc := vibeParseQuery(vibeStrengthLimit.ReplaceAllString(text, " "))
			intent := extractVibeIntent(text, &vc)
			if vc.MaxAbv != 500 || vc.MinAbv != 0 {
				t.Fatalf("limits: %+v, summary %v", vc, intent.summary(vc))
			}
		})
	}
}

func TestVibeNegationAndColor(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		text string
		p    store.Product
		want bool
	}{
		{"не сухое вино", store.Product{Kind: "wine", Tags: []string{"dry"}}, false},
		{"не сухое вино", store.Product{Kind: "wine", Tags: []string{"sweet"}}, true},
		{"белое вино", store.Product{Kind: "wine", Name: "Bordeaux Rouge", Tags: []string{"white"}}, false},
		{"белое вино", store.Product{Kind: "wine", Name: "Chablis", Tags: []string{"white"}}, true},
	} {
		t.Run(tc.text+tc.p.Name, func(t *testing.T) {
			t.Parallel()
			_, vc := vibeParseQuery(tc.text)
			intent := extractVibeIntent(tc.text, &vc)
			if got := intent.matches(tc.p, vc); got != tc.want {
				t.Fatalf("got %v intent=%+v vc=%+v", got, intent, vc)
			}
		})
	}
}

func TestVibeDislikeVerbsExcludeKind(t *testing.T) {
	t.Parallel()
	for _, text := range []string{"ненавижу ликер", "не люблю ликер"} {
		t.Run(text, func(t *testing.T) {
			t.Parallel()
			words, vc := vibeParseQuery(text)
			intent := extractVibeIntent(text, &vc)
			for _, w := range words {
				if w == "ликер" {
					t.Fatalf("negated kind leaked into words %v", words)
				}
			}
			if intent.matches(store.Product{Kind: "liqueur"}, vc) {
				t.Fatalf("liqueur matched %q intent=%+v vc=%+v", text, intent, vc)
			}
			if !intent.matches(store.Product{Kind: "wine"}, vc) {
				t.Fatalf("wine rejected %q intent=%+v vc=%+v", text, intent, vc)
			}
		})
	}
}

func TestVibeWeakRussianInput(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	for _, query := range []string{"{{сахар}}", "посоветуй", "что-нибудь"} {
		t.Run(query, func(t *testing.T) {
			t.Parallel()
			rec := doReq(
				t,
				s,
				http.MethodPost,
				"/v1/vibe/recommendations",
				"",
				map[string]any{"vibe_text": query},
			)
			out := decodeRec(t, rec.Body.Bytes())
			if rec.Code != http.StatusOK || len(out.Items) != 3 {
				t.Fatalf("unexpected items: %+v", out.Items)
			}
		})
	}
}

func TestVibeContradictoryCiderNames(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ query, name, tag string }{
		{"сладкий сидр", "Apple Dry", "sweet"},
		{"сухой сидр", "Apple Semi-Sweet", "dry"},
	} {
		_, vc := vibeParseQuery(tc.query)
		intent := extractVibeIntent(tc.query, &vc)
		if intent.matches(
			store.Product{
				Kind: "cider",
				Name: tc.name,
				Tags: []string{tc.tag},
			},
			vc,
		) {
			t.Fatalf("%q accepted %q", tc.query, tc.name)
		}
	}
}

func TestVibeFilmEveningHasNoPartyReason(t *testing.T) {
	t.Parallel()
	s := newMoodTestServer()
	for _, query := range []string{"Кино дома, до 1 500 ₽", "Плед, дождь за окном и фильм дома"} {
		rec := doReq(
			t,
			s,
			http.MethodPost,
			"/v1/vibe/recommendations",
			"",
			map[string]any{"vibe_text": query},
		)
		out := decodeRec(t, rec.Body.Bytes())
		if len(out.Items) == 0 {
			t.Fatalf("no results for %q", query)
		}
		for _, item := range out.Items {
			if strings.Contains(item.Reason, "вечеринка") {
				t.Fatalf("%q: %s", query, item.Reason)
			}
		}
	}
}

func TestVibeStrengthRange(t *testing.T) {
	t.Parallel()
	for _, query := range []string{"сидр от 4% и до 5%", "сидр до 5% и от 4%", "сидр от 3% от 4% до 6% до 5%"} {
		_, vc := vibeParseQuery(vibeStrengthLimit.ReplaceAllString(query, " "))
		intent := extractVibeIntent(query, &vc)
		if vc.MinAbv != 400 || vc.MaxAbv != 500 {
			t.Fatalf("%q: limits %+v", query, vc)
		}
		p := vibeTestProduct("cider", "x", "", nil)
		p.AbvBp = 450
		if !intent.matches(p, vc) {
			t.Fatalf("%q: within range rejected", query)
		}
		p.AbvBp = 501
		if intent.matches(p, vc) {
			t.Fatalf("%q: above range accepted", query)
		}
	}
}

func TestVibeSpiritAndBeerStyles(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query, kind, name string
		tags              []string
		want              bool
	}{
		{"джин без виски", "spirits", "London Dry Gin", nil, true},
		{"джин без виски", "spirits", "Scotch Whisky", nil, false},
		{"без виски", "spirits", "London Dry Gin", nil, true},
		{"без виски", "spirits", "Bourbon", nil, false},
		{"романтический вечер", "wine", "Wine", nil, true},
		{"подарок любителю джина", "spirits", "London Dry Gin", nil, true},
		{"ромом", "spirits", "White Rum", nil, true},
		{"водки", "spirits", "Vodka", nil, true},
		{"коньяком", "spirits", "Cognac", nil, true},
		{"тёмное пиво", "beer", "Dark Stout", []string{"light"}, true},
		{"тёмное пиво", "beer", "Pale Ale", []string{"dark"}, false},
		{"светлое пиво", "beer", "Pale Ale", []string{"dark"}, true},
		{"свет в тёмной комнате", "wine", "Wine", nil, true},
		{"без тёмного пива", "beer", "Dark Stout", nil, false},
		{"не тёмное пиво", "beer", "Pale Ale", nil, true},
		{"вино или джин", "wine", "Wine", nil, true},
		{"вино или тёмное пиво", "wine", "Wine", nil, true},
		{"коньяк", "spirits", "Brandy", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.query+tc.name, func(t *testing.T) {
			t.Parallel()
			_, vc := vibeParseQuery(tc.query)
			intent := extractVibeIntent(tc.query, &vc)
			p := store.Product{Kind: tc.kind, Name: tc.name, Tags: tc.tags}
			if got := intent.matches(p, vc); got != tc.want {
				t.Fatalf("got %v, intent %+v, constraints %+v", got, intent, vc)
			}
		})
	}
}

func TestVibeFortifiedKinds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		query, kind, name string
		want              bool
	}{
		{"Портвейн не дороже 3 000 ₽", "vermouth", "Ruby Port", true},
		{"Портвейн не дороже 3 000 ₽", "vermouth", "Bianco Vermouth", false},
		{"портвейн без вермута", "vermouth", "Tawny Port", true},
		{"портвейн без вермута", "vermouth", "Bianco Vermouth", false},
		{"вермут без портвейна", "vermouth", "Bianco Vermouth", true},
		{"вермут без портвейна", "vermouth", "Ruby Port", false},
		{"херес", "vermouth", "Fino Sherry", true},
		{"sherry", "vermouth", "Ruby Port", false},
		{"мадера", "vermouth", "Madeira", true},
		{"madeira", "vermouth", "Bianco Vermouth", false},
		{"port", "vermouth", "Porter", false},
		{"porter", "beer", "Porter", true},
		{"airport", "beer", "Lager", true},
		{"без портвейна", "wine", "Wine", true},
		{"без портвейна", "vermouth", "Ruby Port", false},
		{"портвейн или вино", "wine", "Wine", true},
		{"портвейн или вино", "vermouth", "Fino Sherry", false},
	} {
		t.Run(tc.query+tc.name, func(t *testing.T) {
			t.Parallel()
			_, vc := vibeParseQuery(tc.query)
			intent := extractVibeIntent(tc.query, &vc)
			p := store.Product{Kind: tc.kind, Name: tc.name, PriceMinor: 200000}
			if got := intent.matches(p, vc); got != tc.want {
				t.Fatalf("matches=%v want=%v intent=%+v", got, tc.want, intent)
			}
		})
	}
}

func TestVibeContextReasonUsesProductTags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		query string
		tags  []string
		want  string
	}{
		{"фильм дома", []string{"coffee", "evening"}, "Кофейный профиль для вечера"},
		{"фильм дома", []string{"evening"}, "Повод: вечер"},
		{"вечер с друзьями", []string{"friends"}, "Повод: встреча с друзьями"},
		{"пикник", []string{"picnic"}, "Повод: пикник"},
		{"фильм дома", nil, "Вид напитка: пиво"},
	} {
		_, vc := vibeParseQuery(tc.query)
		intent := extractVibeIntent(tc.query, &vc)
		p := vibeTestProduct("beer", "Beer", "", tc.tags)
		got := intent.reason(
			recommendScored{p: p, score: 0, hits: nil, phrases: nil, scene: 0, sceneReason: ""},
			nil,
		)
		if got != tc.want {
			t.Errorf("%q: got %q want %q", tc.query, got, tc.want)
		}
	}
}

package gateway

import (
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

// R2: every input class returns a non-empty ranked list with Russian
// reasons, never 500 — TEI up (live) and TEI down (dict-only, this file).

func hasCyrillicText(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}

	return false
}

func newMoodTestServer() *Server {
	st := store.NewMemory()
	st.SeedProduct(store.Product{
		ID: "m1", SKU: "M-RED", Name: "Soft Red Evening", Description: "",
		Kind: "wine", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 0,
		PriceMinor: 1000, Currency: "RUB",
		Tags:      []string{"red", "smooth", "soft", "evening", "dinner"},
		PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	})
	st.SeedProduct(store.Product{
		ID: "m2", SKU: "M-PARTY", Name: "Party Craft Fun", Description: "",
		Kind: "beer", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 0,
		PriceMinor: 200, Currency: "RUB",
		Tags:      []string{"party", "friends", "festive", "celebration", "sparkling"},
		PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	})
	st.SeedProduct(store.Product{
		ID: "m3", SKU: "M-GIFT", Name: "Premium Gift Reserve", Description: "",
		Kind: "spirits", Brand: "B", AbvBp: 0, VolumeMl: 0, VintageYear: 0,
		PriceMinor: 3000, Currency: "RUB",
		Tags:      []string{"premium", "gift", "oak", "digestif"},
		PhotoURLs: nil, InStock: true, CreatedAt: time.Time{},
	})

	return New(st, auth.NewManager("testsecret"), "whsecret")
}

// TestVibeMoodDictCoverage pins the R2 case matrix at the dictionary level:
// every mood query must expand to catalog tags (no zero-hint queries).
func TestVibeMoodDictCoverage(t *testing.T) {
	t.Parallel()
	cases := []string{
		"мне грустно",
		"скучно",
		"устал после работы",
		"хочу расслабиться",
		"праздник, отличное настроение",
		"нервы, нужен вечер тишины",
		"i feel sad",
		"party tonight",
		"tired, want to relax",
	}
	for _, q := range cases {
		t.Run(q, func(t *testing.T) {
			t.Parallel()
			exp := vibeExpand(q)
			if len(exp.tags) == 0 && len(exp.kinds) == 0 && len(exp.occasions) == 0 {
				t.Fatalf("query %q expands to nothing", q)
			}
		})
	}
}

// TestRecommendMoodMatrix pins the whole R2 matrix at the HTTP level in
// dict-only mode (no embedder): 200, non-empty, Russian reasons, no echo.
func TestRecommendMoodMatrix(t *testing.T) {
	t.Parallel()
	ramble := strings.Repeat("вино и вечер с друзьями, ", 25)
	cases := []string{
		"мне грустно",
		"скучно",
		"устал после работы",
		"хочу расслабиться",
		"праздник, отличное настроение",
		"нервы, нужен вечер тишины",
		"что-нибудь",
		"посоветуй",
		"а",
		"😀",
		ramble,
		"' OR 1=1 --",
		"<script>alert(1)</script>",
		"12345",
		"asdfgh qwerty",
		"i feel sad",
		"party tonight",
	}
	for _, q := range cases {
		t.Run(q, func(t *testing.T) {
			t.Parallel()
			s := newMoodTestServer()
			rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
				"vibe_text": q,
			})
			if rec.Code != http.StatusOK {
				t.Fatalf("query %q: code=%d body=%s", q, rec.Code, rec.Body.String())
			}
			out := decodeRec(t, rec.Body.Bytes())
			if len(out.Items) == 0 {
				t.Fatalf("query %q: empty items", q)
			}
			for _, it := range out.Items {
				if it.Reason == "" || !hasCyrillicText(it.Reason) {
					t.Fatalf("query %q: non-Russian reason %q", q, it.Reason)
				}
				if strings.Contains(it.Reason, "<") || strings.Contains(it.Reason, ">") {
					t.Fatalf("query %q: reason echoes markup %q", q, it.Reason)
				}
			}
		})
	}
}

// TestRecommendMoodSpecific pins that mood queries actually match (not just
// the popular default) against mood-tagged products.
func TestRecommendMoodSpecific(t *testing.T) {
	t.Parallel()
	cases := []string{
		"мне грустно",
		"скучно",
		"i feel sad",
		"party tonight",
	}
	for _, q := range cases {
		t.Run(q, func(t *testing.T) {
			t.Parallel()
			s := newMoodTestServer()
			rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
				"vibe_text": q, "limit": 3,
			})
			if rec.Code != http.StatusOK {
				t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
			}
			out := decodeRec(t, rec.Body.Bytes())
			if len(out.Items) == 0 {
				t.Fatal("empty items")
			}
			if out.Items[0].Reason == "популярный выбор" {
				t.Fatalf("query %q fell back to popular default: %+v", q, out.Items[0])
			}
		})
	}
}

// TestRecommendFilterFallback pins the last fallback-chain link: filters
// that exclude everything still yield the popular default, never [].
func TestRecommendFilterFallback(t *testing.T) {
	t.Parallel()
	s := newMoodTestServer()
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
		"vibe_text": "мне грустно", "preferred_kinds": []string{"no-such-kind"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	out := decodeRec(t, rec.Body.Bytes())
	if len(out.Items) == 0 {
		t.Fatal("expected popular fallback, got []")
	}
	for _, it := range out.Items {
		if it.Reason == "" || !hasCyrillicText(it.Reason) {
			t.Fatalf("non-Russian reason %q", it.Reason)
		}
	}
}

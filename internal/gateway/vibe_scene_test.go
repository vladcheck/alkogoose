package gateway

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

func TestSceneEvidence(t *testing.T) {
	t.Parallel()
	cases := []struct {
		query, tag string
		strength   int
		reason     string
	}{
		{"Барбекю на даче", "bbq", 2, "барбекю"},
		{"Настольные игры с друзьями", "friends", 2, "друзьями"},
		{"Читаю зимой у камина", "winter", 2, "зим"},
		{"Кино под дождем", "evening", 1, "вечер"},
		{"Суши и роллы", "fish", 0, ""},
		{"Роллы с лососем", "fish", 2, "рыба"},
		{"Настолок с друзьями", "friends", 2, "друзьями"},
		{"Мясо на углях", "bbq", 2, "барбекю"},
		{"Мороз за окном", "winter", 2, "зим"},
		{"Паста с томатным соусом", "dinner", 0, ""},
		{"Паста с томатным соусом", "tomato-pasta", 2, "томатным"},
		{"Паста со сливочным соусом", "tomato-pasta", 0, ""},
		{"К пасте с помидорами", "tomato-pasta", 2, "томатным"},
		{"Паста без томатов", "tomato-pasta", 0, ""},
		{"Фен сушит волосы", "sushi", 0, ""},
		{"Суши дома", "sushi", 2, "суши"},
		{"Ливень за окном", "cinema", 0, ""},
		{"Дождь за окном", "cinema", 0, ""},
		{"Дождь и фильм", "cinema", 2, "кино"},
		{"Крепкий виски", "strong", 0, ""},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			t.Parallel()
			p := vibeTestProduct("wine", "Test", "", []string{tc.tag})
			strength, reason := sceneEvidence(tc.query, p)
			if strength != tc.strength || !strings.Contains(reason, tc.reason) {
				t.Fatalf("got %d %q", strength, reason)
			}
		})
	}
}

func TestSceneEvidenceSurvivesPickerAndFallback(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			provider := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					if status != http.StatusOK {
						w.WriteHeader(status)

						return
					}
					_, _ = io.WriteString(
						w,
						`{"choices":[{"message":{"content":"{\"picks\":[2,1]}"}}]}`,
					)
				}),
			)
			defer provider.Close()
			s := newTestServer()
			st, ok := s.Store.(*store.Memory)
			if !ok {
				t.Fatal("unexpected store")
			}
			for _, tc := range []struct {
				name string
				tags []string
			}{
				{"Confirmed", []string{"winter"}}, {"Generic", []string{"evening"}},
			} {
				p := vibeTestProduct("beer", tc.name, "", tc.tags)
				p.ID, p.SKU = tc.name, tc.name
				st.SeedProduct(p)
			}
			s.VibePicker = vibe.NewChatPicker(provider.URL, "key", "model")
			rec := doReq(
				t,
				s,
				http.MethodPost,
				"/v1/vibe/recommendations",
				"",
				map[string]any{"vibe_text": "Зимой у камина"},
			)
			result := decodeRec(t, rec.Body.Bytes())
			if len(result.Items) == 0 || result.Items[0].Card["name"] != "Confirmed" ||
				!strings.Contains(result.Items[0].Reason, "зим") {
				t.Fatalf("confirmed scene did not rank first: %+v", result.Items)
			}
		})
	}
}

func TestWeakSceneDiversityKeepsStrongEvidence(t *testing.T) {
	t.Parallel()
	makeRanked := func(id, brand string, tags ...string) recommendScored {
		p := vibeTestProduct("liqueur", id, brand, tags)
		p.ID = id

		return recommendScored{p: p}
	}
	weak := []recommendScored{
		makeRanked("a", "Bepi", "evening"),
		makeRanked("b", "Bepi", "evening"),
		makeRanked("c", "Bepi", "evening"),
		makeRanked("d", "Other"),
	}
	got := rankVibeScenes(weak, "кино")
	if got[0].p.ID != "a" || got[2].p.ID != "d" {
		t.Fatalf("weak scene diversity: %v, %v", got[0].p.ID, got[2].p.ID)
	}
	strong := []recommendScored{
		makeRanked("a", "Bepi", "cinema"),
		makeRanked("b", "Bepi", "cinema"),
		makeRanked("c", "Bepi", "cinema"),
		makeRanked("d", "Other"),
	}
	got = rankVibeScenes(strong, "кино")
	if got[2].p.ID != "c" {
		t.Fatalf("strong scene evidence displaced by %q", got[2].p.ID)
	}
}

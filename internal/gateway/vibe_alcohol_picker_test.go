package gateway

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

func TestVibeAlcoholPickerEligibility(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			provider := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					calls.Add(1)
					if status != http.StatusOK {
						w.WriteHeader(status)

						return
					}
					var req struct {
						Messages []struct {
							Content string `json:"content"`
						} `json:"messages"`
					}
					err := json.NewDecoder(r.Body).
						Decode(&req)
					if err != nil ||
						len(req.Messages) < 2 {
						t.Error("invalid picker payload")
						w.WriteHeader(http.StatusBadRequest)

						return
					}
					var data struct {
						Candidates []struct {
							Name string `json:"name"`
						} `json:"candidates"`
					}
					err = json.Unmarshal([]byte(req.Messages[1].Content), &data)
					if err != nil {
						t.Error(err)

						return
					}
					for _, p := range data.Candidates {
						if strings.Contains(p.Name, "Unsafe") {
							t.Errorf("unsafe picker input: %q", p.Name)
						}
					}
					_, _ = io.WriteString(
						w,
						`{"choices":[{"message":{"content":"{\"picks\":[1,2]}"}}]}`,
					)
				}),
			)
			defer provider.Close()
			st := store.NewMemory()
			for _, p := range []store.Product{
				{SKU: "zero", Name: "Safe zero", Kind: "beer", AbvMode: "exact", NonAlcoholic: true},
				{SKU: "trace", Name: "Safe trace", Kind: "beer", AbvMode: "max", AbvBp: 3, NonAlcoholic: true},
				{SKU: "strong", Name: "Unsafe strong", Kind: "beer", AbvBp: 500},
				{SKU: "unknown", Name: "Unsafe unknown", Kind: "beer"},
			} {
				p.PriceMinor = 10000
				p.Currency = "RUB"
				p.InStock = true
				st.SeedProduct(p)
			}
			st.SeedShops()
			s := New(st, auth.NewManager("test"), "test")
			s.VibePicker = vibe.NewChatPicker(provider.URL, "test", "test")
			res := doReq(
				t,
				s,
				http.MethodPost,
				"/v1/vibe/recommendations",
				"",
				map[string]any{"vibe_text": "безалк", "limit": 3},
			)
			got := decodeRec(t, res.Body.Bytes())
			if len(got.Items) == 0 {
				t.Fatalf("no eligible items: %s", res.Body)
			}
			for _, item := range got.Items {
				name, _ := item.Card["name"].(string)
				if strings.Contains(name, "Unsafe") {
					t.Errorf("unsafe output: %s", res.Body)
				}
			}
			if calls.Load() == 0 {
				t.Fatal("picker was not called for eligible alternatives")
			}
			before := calls.Load()
			empty := doReq(
				t,
				s,
				http.MethodPost,
				"/v1/vibe/recommendations",
				"",
				map[string]any{"vibe_text": "безалкогольное, но крепче 5%"},
			)
			if got := decodeRec(t, empty.Body.Bytes()); len(got.Items) != 0 || got.Hint == "" {
				t.Fatalf("expected no-match: %s", empty.Body)
			}
			if calls.Load() != before {
				t.Fatal("picker called for contradictory constraints")
			}
		})
	}
}

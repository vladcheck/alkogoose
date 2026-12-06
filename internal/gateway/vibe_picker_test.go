package gateway

import (
	"encoding/json/v2"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

func TestVibePickerOrdersEligibleCandidates(t *testing.T) {
	t.Parallel()
	firstName := make(chan string, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" ||
			r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("unexpected provider request")
		}
		var request struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		var payload struct {
			Vibe       string `json:"vibe"`
			Candidates []struct {
				Name string `json:"name"`
			} `json:"candidates"`
		}
		err := json.UnmarshalRead(r.Body, &request)
		if err != nil || len(request.Messages) != 2 || request.Model != "demo-model" {
			t.Error("malformed provider request")
			w.WriteHeader(http.StatusBadRequest)

			return
		}
		err = json.Unmarshal([]byte(request.Messages[1].Content), &payload)
		if err != nil || len(payload.Candidates) != 2 || !strings.Contains(payload.Vibe, "бла") {
			t.Error("wrong shortlist or description")
			w.WriteHeader(http.StatusBadRequest)

			return
		}
		firstName <- payload.Candidates[1].Name
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"picks\":[99,2,2,1]}"}}]}`)
	}))
	defer provider.Close()
	s := newTestServer()
	s.VibePicker = vibe.NewChatPicker(provider.URL+"/v1", "test-key", "demo-model")
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "",
		map[string]any{"vibe_text": "бла зю фрх до 10 рублей"})
	result := decodeRec(t, rec.Body.Bytes())
	select {
	case name := <-firstName:
		if len(result.Items) != 2 || result.Items[0].Card["name"] != name {
			t.Fatalf("provider order not applied: %+v", result.Items)
		}
	default:
		t.Fatal("provider did not receive the eligible shortlist")
	}
}

func TestVibePickerFailureKeepsRecommendations(t *testing.T) {
	t.Parallel()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer provider.Close()
	s := newTestServer()
	s.VibePicker = vibe.NewChatPicker(provider.URL, "test-key", "demo-model")
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "",
		map[string]any{"vibe_text": "бла зю фрх"})
	result := decodeRec(t, rec.Body.Bytes())
	if len(result.Items) != 3 {
		t.Fatalf("local recommendations missing: %+v", result.Items)
	}
}

func TestVibePickerReceivesConsistentFruitTags(t *testing.T) {
	t.Parallel()
	shortlist := make(chan bool, 1)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		err := json.UnmarshalRead(r.Body, &request)
		if err != nil || len(request.Messages) != 2 {
			t.Error("invalid provider request")
			w.WriteHeader(http.StatusBadRequest)

			return
		}
		var payload struct {
			Candidates []struct {
				Name string   `json:"name"`
				Tags []string `json:"tags"`
			} `json:"candidates"`
		}
		err = json.Unmarshal([]byte(request.Messages[1].Content), &payload)
		if err != nil || len(payload.Candidates) != 2 {
			t.Errorf("expected two eligible candidates, got %+v: %v", payload.Candidates, err)
			w.WriteHeader(http.StatusBadRequest)

			return
		}
		for _, candidate := range payload.Candidates {
			if !strings.HasPrefix(candidate.Name, "Cherry ") ||
				!slices.Contains(
					candidate.Tags,
					"cherry",
				) || slices.Contains(candidate.Tags, "pear") {
				t.Errorf("incorrect candidate facts: %+v", candidate)
			}
		}
		shortlist <- true
		_, _ = io.WriteString(w, `{"choices":[{"message":{"content":"{\"picks\":[2,1]}"}}]}`)
	}))
	defer provider.Close()
	s := newTestServer()
	st, ok := s.Store.(*store.Memory)
	if !ok {
		t.Fatal("unexpected store")
	}
	for name, tag := range map[string]string{
		"Cherry Orchard Cider": "pear",
		"Cherry Estate Cider":  "cherry",
		"Pear Orchard Cider":   "cherry",
	} {
		p := vibeTestProduct("cider", name, "", []string{tag})
		p.ID, p.SKU = name, name
		st.SeedProduct(p)
	}
	s.VibePicker = vibe.NewChatPicker(provider.URL, "key", "model")
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "",
		map[string]any{"vibe_text": "Вишнёвый сидр"})
	select {
	case <-shortlist:
	default:
		t.Fatal("provider did not receive the eligible shortlist")
	}
	result := decodeRec(t, rec.Body.Bytes())
	if len(result.Items) != 2 {
		t.Fatalf("unexpected recommendations: %+v", result.Items)
	}
	for _, item := range result.Items {
		if !strings.Contains(item.Reason, "вишн") || strings.Contains(item.Reason, "груш") {
			t.Errorf("incorrect recommendation reason: %q", item.Reason)
		}
	}
}

func TestVibePickerConstraintsAndFallback(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusOK, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()
			provider := httptest.NewServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if status != http.StatusOK {
						w.WriteHeader(status)

						return
					}
					var request struct {
						Messages []struct {
							Content string `json:"content"`
						} `json:"messages"`
					}
					err := json.UnmarshalRead(r.Body, &request)
					if err != nil || len(request.Messages) != 2 {
						t.Error("invalid request")

						return
					}
					var payload struct {
						Candidates []struct {
							Name       string `json:"name"`
							PriceMinor int64  `json:"price_minor"`
							Currency   string `json:"currency"`
							AbvBp      int    `json:"abv_bp"`
						} `json:"candidates"`
					}
					err = json.Unmarshal([]byte(request.Messages[1].Content), &payload)
					if err != nil {
						t.Error(err)

						return
					}
					for _, c := range payload.Candidates {
						if !strings.Contains(c.Name, "Gin") || c.PriceMinor > 5000 ||
							c.Currency != "RUB" ||
							c.AbvBp != 4000 {
							t.Errorf("invalid candidate: %+v", c)
						}
					}
					_, _ = io.WriteString(
						w,
						`{"choices":[{"message":{"content":"{\"picks\":[999,2,2,1]}"}}]}`,
					)
				}),
			)
			defer provider.Close()
			s := newTestServer()
			st, ok := s.Store.(*store.Memory)
			if !ok {
				t.Fatal("unexpected store")
			}
			for _, name := range []string{"London Gin", "Dry Gin", "Expensive Gin"} {
				p := vibeTestProduct("spirits", name, "", nil)
				p.ID, p.SKU, p.AbvBp = name, name, 4000
				if name == "Expensive Gin" {
					p.PriceMinor = 6000
				}
				st.SeedProduct(p)
			}
			s.VibePicker = vibe.NewChatPicker(provider.URL, "key", "model")
			rec := doReq(
				t,
				s,
				http.MethodPost,
				"/v1/vibe/recommendations",
				"",
				map[string]any{"vibe_text": "джин без виски до 50 рублей"},
			)
			result := decodeRec(t, rec.Body.Bytes())
			if len(result.Items) != 2 {
				t.Fatalf("got items %+v", result.Items)
			}
			for _, item := range result.Items {
				name, ok := item.Card["name"].(string)
				if !ok {
					t.Fatal("missing name")
				}
				if !strings.Contains(name, "Gin") ||
					!strings.Contains(item.Reason, "джин") {
					t.Errorf("unexpected item %+v", item)
				}
			}
		})
	}
}

package gateway

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

type recItem struct {
	Card   map[string]any `json:"card"`
	Score  float64        `json:"score"`
	Reason string         `json:"reason"`
}

type recOut struct {
	Items []recItem `json:"items"`
	Hint  string    `json:"hint"`
}

func decodeRec(t *testing.T, recBody []byte) recOut {
	t.Helper()
	var out recOut
	err := json.Unmarshal(recBody, &out)
	if err != nil {
		t.Fatal(err)
	}
	if out.Items == nil {
		t.Fatal("items must be [] not null")
	}

	return out
}

func TestRecommendKindsOnly(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	// Russian text matches nothing in English descriptions; kind filter must still yield results.
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
		"vibe_text": "красное сухое для ужина", "preferred_kinds": []string{"beer"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	out := decodeRec(t, rec.Body.Bytes())
	if len(out.Items) == 0 {
		t.Fatal("expected kind-filtered products, got []")
	}
	for _, it := range out.Items {
		kind, _ := it.Card["kind"].(string)
		if kind != "beer" {
			t.Fatalf("expected only beer, got kind=%q", kind)
		}
		if it.Score < 0.1 {
			t.Fatalf("expected base score >= 0.1, got %v", it.Score)
		}
	}
}

func TestRecommendOccasionsBoost(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
		"vibe_text": "вечер с друзьями", "occasion_tags": []string{"party"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	out := decodeRec(t, rec.Body.Bytes())
	if len(out.Items) == 0 {
		t.Fatal("expected occasion-filtered products, got []")
	}
	top := out.Items[0].Score
	bottom := out.Items[len(out.Items)-1].Score
	if !(top > bottom) {
		t.Fatalf(
			"expected party-matching products boosted above non-matching (top=%v bottom=%v)",
			top,
			bottom,
		)
	}
	if top < 0.4 {
		t.Fatalf("expected top score >= base+occasion (0.4), got %v", top)
	}
}

func TestRecommendTextPlusFilters(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
		"vibe_text":       "crisp lager",
		"preferred_kinds": []string{"wine", "beer"},
		"occasion_tags":   []string{"party"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	out := decodeRec(t, rec.Body.Bytes())
	if len(out.Items) == 0 {
		t.Fatal("expected combined matches, got []")
	}
	best := out.Items[0]
	// crisp+lager hits (0.2) + party occasion (0.3) + base (0.1) = 0.6 on the party lager.
	if best.Score < 0.6 {
		t.Fatalf("expected text+occasion combo >= 0.6, got %v reason=%q", best.Score, best.Reason)
	}
}

func TestRecommendEmptyStore(t *testing.T) {
	t.Parallel()
	s := New(store.NewMemory(), auth.NewManager("testsecret"), "whsecret")
	rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
		"vibe_text": "dry red", "preferred_kinds": []string{"wine"},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	out := decodeRec(t, rec.Body.Bytes())
	if len(out.Items) != 0 || out.Hint == "" {
		t.Fatalf("expected empty items + hint, got %+v", out)
	}
}

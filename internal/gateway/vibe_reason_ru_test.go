package gateway

import (
	"net/http"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

// Reasons and hints face Russian-speaking users: they must read Russian,
// never the English rule-engine internals ("matches dry, red").

func TestVibeReasonRussian(t *testing.T) {
	t.Parallel()
	p := vibeTestProduct("wine", "Dry Red", "dry red", []string{"dry", "red"})
	an := vibeAnalyzeWords(vibeTokenize("красное сухое"))
	s, hits := scoreRecommendProduct(p, an, nil, vibeNoConstraints())
	r := recommendReason(
		recommendScored{p: p, score: s, hits: hits, phrases: an.phrases, scene: 0, sceneReason: ""},
		nil,
		nil,
	)
	if strings.Contains(r, "matches") || strings.Contains(r, "popular pick") {
		t.Fatalf("reason must be Russian, got %q", r)
	}
	if !strings.Contains(r, "сухое") || !strings.Contains(r, "красное") {
		t.Fatalf("reason must name matched tags in Russian, got %q", r)
	}
}

func TestVibeReasonRussianFallback(t *testing.T) {
	t.Parallel()
	p := vibeTestProduct("wine", "X", "", []string{"plain"})
	r := recommendReason(
		recommendScored{p: p, score: 0, hits: nil, phrases: nil, scene: 0, sceneReason: ""},
		nil,
		nil,
	)
	if r == "" || strings.Contains(r, "popular pick") {
		t.Fatalf("fallback reason must be Russian and non-empty, got %q", r)
	}
	if !strings.Contains(strings.ToLower(r), "популяр") {
		t.Fatalf("fallback reason must read as a popular pick in Russian, got %q", r)
	}
}

func TestRecommendHintRussian(t *testing.T) {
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
	if strings.Contains(out.Hint, "try a different vibe") {
		t.Fatalf("hint must be Russian, got %q", out.Hint)
	}
}

package gateway

import (
	"context"
	"crypto/sha256"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) selectVibeRecommendations(
	ctx context.Context,
	text string,
	ranked, grounded []recommendScored,
	vectorScores map[string]float64,
	limit int,
	preserveStrengthOrder bool,
) []recommendScored {
	if len(grounded) == 0 {
		hasVectorMatch := slices.ContainsFunc(ranked, func(r recommendScored) bool {
			return vectorScores[r.p.ID] > 0
		})
		if !hasVectorMatch && !preserveStrengthOrder {
			// A stable seed varies the selection by description without changing it on reload.
			seed := sha256.Sum256([]byte(strings.Join(strings.Fields(strings.ToLower(text)), " ")))
			//nolint:gosec // Stable catalog ordering, no security use.
			random := rand.New(rand.NewChaCha8(seed))
			random.Shuffle(
				len(ranked),
				func(i, j int) { ranked[i], ranked[j] = ranked[j], ranked[i] },
			)
		}
		ranked = preferDifferentVibeKinds(ranked)
		grounded = ranked
	}
	grounded = expandWeakSceneFallback(grounded, ranked, text)
	if s.VibePicker == nil || len(ranked) < 2 {
		return grounded
	}
	shortlist := ranked[:min(len(ranked), 24)]
	candidates := make([]store.Product, len(shortlist))
	for i, r := range shortlist {
		candidates[i] = r.p
	}
	picks, err := s.VibePicker.Pick(ctx, text, candidates, min(limit, 3))
	if err != nil {
		return grounded
	}
	out := make([]recommendScored, 0, min(limit, len(ranked)))
	seen := map[string]bool{}
	for _, i := range picks {
		if i < 0 || i >= len(shortlist) || seen[shortlist[i].p.ID] {
			continue
		}
		out = append(out, shortlist[i])
		seen[shortlist[i].p.ID] = true
		if len(out) == limit {
			break
		}
	}
	for _, r := range grounded {
		if !seen[r.p.ID] {
			out = append(out, r)
		}
	}
	out = rankVibeScenes(out, text)

	return out[:min(limit, len(out))]
}

func preferDifferentVibeKinds(ranked []recommendScored) []recommendScored {
	seen := map[string]bool{}
	out := make([]recommendScored, 0, len(ranked))
	var rest []recommendScored
	for _, r := range ranked {
		if seen[r.p.Kind] {
			rest = append(rest, r)

			continue
		}
		out = append(out, r)
		seen[r.p.Kind] = true
	}

	return append(out, rest...)
}

// expandWeakSceneFallback admits eligible alternatives when the scene match is broad.
func expandWeakSceneFallback(grounded, ranked []recommendScored, text string) []recommendScored {
	if len(grounded) == 0 || grounded[0].scene != 1 {
		return grounded
	}
	seen := map[string]bool{}
	for _, r := range grounded {
		seen[r.p.ID] = true
	}
	for _, r := range ranked {
		if !seen[r.p.ID] {
			grounded = append(grounded, r)
		}
	}

	return rankVibeScenes(grounded, text)
}

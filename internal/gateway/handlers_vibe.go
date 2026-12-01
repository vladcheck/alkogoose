package gateway

import (
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) handleRecommend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VibeText      string   `json:"vibe_text"`
		OccasionTags  []string `json:"occasion_tags"`
		PreferredKind []string `json:"preferred_kinds"`
		MaxPrice      int64    `json:"max_price"`
		Budget        int64    `json:"budget"`
		Limit         int      `json:"limit"`
	}
	err := decodeJSON(r, &body)
	if err != nil || strings.TrimSpace(body.VibeText) == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "vibe_text is required")

		return
	}
	limit := recommendLimit(body.Limit)
	priceCap := recommendPriceCap(body.MaxPrice, body.Budget)
	words := strings.Fields(strings.ToLower(body.VibeText))
	products, _ := s.Store.ListProducts(store.ProductFilter{
		Kind: "", Brand: "", MinPrice: 0, MaxPrice: 0, MinAbv: 0, MaxAbv: 0,
		MinVintage: 0, MaxVintage: 0, Query: "", HasMin: false, HasMax: false,
	}, 1, 1000)
	ranked := rankRecommendations(
		products,
		words,
		body.OccasionTags,
		body.PreferredKind,
		priceCap,
		limit,
	)
	items := recommendItems(ranked, body.OccasionTags, body.PreferredKind)
	resp := map[string]any{"items": items, "request_id": uuid.NewString()}
	if len(ranked) == 0 {
		resp["hint"] = "try a different vibe, e.g. dry red wine for a date"
	}
	writeJSON(w, http.StatusOK, resp)
}

type recommendScored struct {
	p     store.Product
	score float64
	hits  []string
}

// recommendLimit clamps the requested result count to the [1, 50] window.
func recommendLimit(limit int) int {
	if limit <= 0 {
		return 10
	}
	if limit > 50 {
		return 50
	}

	return limit
}

// recommendPriceCap prefers MaxPrice, falling back to the legacy Budget.
func recommendPriceCap(maxPrice, budget int64) int64 {
	if maxPrice != 0 {
		return maxPrice
	}

	return budget
}

// rankRecommendations filters by kind and price, scores the rest, and keeps
// the top limit entries.
func rankRecommendations(
	products []store.Product,
	words, occasionTags, preferredKind []string,
	priceCap int64,
	limit int,
) []recommendScored {
	ranked := []recommendScored{}
	for _, p := range products {
		if len(preferredKind) > 0 && !slices.Contains(preferredKind, p.Kind) {
			continue
		}
		if priceCap > 0 && p.PriceMinor > priceCap {
			continue
		}
		score, hits := scoreRecommendProduct(p, words, occasionTags)
		ranked = append(ranked, recommendScored{p: p, score: score, hits: hits})
	}
	slices.SortFunc(ranked, func(a, b recommendScored) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}

			return 1
		}

		return strings.Compare(a.p.ID, b.p.ID)
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	return ranked
}

// scoreRecommendProduct rates one product against the vibe words and occasion.
func scoreRecommendProduct(p store.Product, words, occasionTags []string) (float64, []string) {
	hay := strings.ToLower(
		p.Name + " " + p.Description + " " + strings.Join(p.Tags, " ") + " " + p.Kind,
	)
	var hits []string
	for _, wd := range words {
		if len(wd) < 3 {
			continue
		}
		if strings.Contains(hay, wd) {
			hits = append(hits, wd)
		}
	}
	score := 0.1 + recommendOccasionBonus(p, occasionTags) + recommendTextBonus(hits)

	return score, hits
}

// recommendOccasionBonus adds 0.3 when the product matches any occasion tag.
func recommendOccasionBonus(p store.Product, occasionTags []string) float64 {
	loweredTags := make([]string, len(p.Tags))
	for i, tg := range p.Tags {
		loweredTags[i] = strings.ToLower(tg)
	}
	loweredDesc := strings.ToLower(p.Description)
	for _, ot := range occasionTags {
		lot := strings.ToLower(strings.TrimSpace(ot))
		if lot == "" {
			continue
		}
		if slices.Contains(loweredTags, lot) || strings.Contains(loweredDesc, lot) {
			return 0.3
		}
	}

	return 0
}

// recommendTextBonus rewards vibe-word hits, capped at 0.5.
func recommendTextBonus(hits []string) float64 {
	bonus := 0.1 * float64(len(hits))
	if bonus > 0.5 {
		return 0.5
	}

	return bonus
}

// recommendItems renders the ranked products with human-readable reasons.
func recommendItems(ranked []recommendScored, occasionTags, preferredKind []string) []any {
	items := make([]any, 0, len(ranked))
	for _, sc := range ranked {
		items = append(items, map[string]any{
			"card": toCard(
				sc.p,
			),
			"score":  sc.score,
			"reason": recommendReason(sc, occasionTags, preferredKind),
		})
	}
	if items == nil {
		items = []any{}
	}

	return items
}

// recommendReason names why the product matched the request.
func recommendReason(sc recommendScored, occasionTags, preferredKind []string) string {
	reason := ""
	if len(sc.hits) > 0 {
		reason = "matches " + strings.Join(sc.hits, ", ")
	}
	if len(occasionTags) > 0 {
		if reason != "" {
			reason += " "
		}
		reason += "for " + strings.Join(occasionTags, ", ")
	}
	if len(preferredKind) > 0 {
		if reason != "" {
			reason += " "
		}
		reason += "kind " + sc.p.Kind
	}
	if reason == "" {
		reason = "popular pick"
	}

	return reason
}

func (s *Server) handleFeedback(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	var body struct {
		ProductID string `json:"product_id"`
		Rating    int    `json:"rating"`
	}
	err := decodeJSON(
		r,
		&body,
	)
	if err != nil || body.ProductID == "" || body.Rating < 1 ||
		body.Rating > 5 {
		writeErr(w, http.StatusBadRequest, "bad_request", "product_id and rating 1..5 required")

		return
	}
	_, err = s.Store.ProductByID(body.ProductID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "product not found")

		return
	}
	s.Store.RecordFeedback(store.Feedback{
		RequestID: r.PathValue("id"), ProductID: body.ProductID,
		Rating: body.Rating, UserID: u.ID,
	})
	w.WriteHeader(http.StatusAccepted)
}

func (s *Server) handleOccasions(w http.ResponseWriter, r *http.Request) {
	occ := s.Store.ListOccasions()
	out := make([]any, 0, len(occ))
	for _, o := range occ {
		out = append(out, map[string]any{"slug": o.Slug, "title": o.Title})
	}
	writeJSON(w, http.StatusOK, map[string]any{"occasions": out})
}

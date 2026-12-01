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
	words, vc := vibeParseQuery(body.VibeText)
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
		vc,
	)
	items := recommendItems(ranked, body.OccasionTags, body.PreferredKind)
	resp := map[string]any{"items": items, "request_id": uuid.NewString()}
	if len(ranked) == 0 {
		resp["hint"] = "try a different vibe, e.g. dry red wine for a date"
	}
	writeJSON(w, http.StatusOK, resp)
}

type recommendScored struct {
	p       store.Product
	score   float64
	hits    []string
	phrases []string
}

// Score weights: a tag hit beats a name/description hit, which beats a
// kind-only hit. Occasion tags boost on top instead of filtering.
const (
	vibeBaseScore      = 0.1
	vibeTagWeight      = 0.2
	vibeDescWeight     = 0.1
	vibeKindWeight     = 0.05
	vibeExtraTagWeight = 0.05
	vibeMaxTextBonus   = 0.6
	vibeOccasionWeight = 0.3
	vibeImpliedWeight  = 0.1
	vibeVintageBonus   = 0.05
)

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
// the top limit entries. Ties break by SKU so ranking is deterministic.
func rankRecommendations(
	products []store.Product,
	words, occasionTags, preferredKind []string,
	priceCap int64,
	limit int,
	vc vibeConstraints,
) []recommendScored {
	an := vibeAnalyzeWords(words)
	cap := priceCap
	if vc.MaxPrice > 0 && (cap == 0 || vc.MaxPrice < cap) {
		cap = vc.MaxPrice
	}
	ranked := []recommendScored{}
	for _, p := range products {
		if len(preferredKind) > 0 && !slices.Contains(preferredKind, p.Kind) {
			continue
		}
		if cap > 0 && p.PriceMinor > cap {
			continue
		}
		// Unknown ABV passes the strength filter (honest skip).
		if vc.MinAbv > 0 && p.AbvBp != 0 && p.AbvBp < vc.MinAbv {
			continue
		}
		score, hits := scoreRecommendProduct(p, an, occasionTags, vc)
		ranked = append(ranked, recommendScored{p: p, score: score, hits: hits, phrases: an.phrases})
	}
	slices.SortFunc(ranked, func(a, b recommendScored) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}

			return 1
		}
		if a.p.SKU != b.p.SKU {
			return strings.Compare(a.p.SKU, b.p.SKU)
		}

		return strings.Compare(a.p.ID, b.p.ID)
	})
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	return ranked
}

// scoreRecommendProduct rates one product against the analyzed vibe query.
// Every query word takes its best unused match (tag beats name/description)
// plus a small bonus per extra unused tag, and every catalog tag counts at
// most once per product. That way one broadly-expanded word cannot outscore
// two precise ones, while a product covering more of the query still wins.
// Words the dictionary misses fall back to a raw substring match. Hits name
// the matched catalog tags. Excluded tags (from "не X") penalize, an exact
// vintage match boosts; neither touches products without the data.
func scoreRecommendProduct(
	p store.Product,
	an vibeAnalyzed,
	occasionTags []string,
	vc vibeConstraints,
) (float64, []string) {
	lowerName := strings.ToLower(p.Name)
	lowerDesc := strings.ToLower(p.Description)
	lowerKind := strings.ToLower(p.Kind)
	tagSet := make(map[string]bool, len(p.Tags))
	for _, tg := range p.Tags {
		tagSet[strings.ToLower(tg)] = true
	}
	var hits []string
	usedTag := map[string]bool{}
	usedDesc := map[string]bool{}
	seen := map[string]bool{}
	addHit := func(tag string) {
		if !seen[tag] {
			seen[tag] = true
			hits = append(hits, tag)
		}
	}
	text := 0.0
	for _, w := range an.words {
		primary := false
		for _, t := range w.tags {
			lt := strings.ToLower(t)
			switch {
			case tagSet[lt] && !usedTag[lt]:
				usedTag[lt] = true
				if !primary {
					primary = true
					text += vibeTagWeight
				} else {
					text += vibeExtraTagWeight
				}
				addHit(lt)
			case !primary && !usedTag[lt] && !usedDesc[lt] &&
				(strings.Contains(lowerName, lt) || strings.Contains(lowerDesc, lt)):
				usedDesc[lt] = true
				primary = true
				text += vibeDescWeight
				addHit(lt)
			}
		}
		// Raw-word fallback for words the dictionary misses (e.g. a style
		// name straight from the catalog). Words with an expansion never
		// reach it, so nothing is ever counted twice.
		if !primary && len(w.tags) == 0 && len([]rune(w.word)) >= 3 {
			switch {
			case tagSet[w.word] && !usedTag[w.word]:
				usedTag[w.word] = true
				text += vibeTagWeight
				addHit(w.word)
			case !usedTag[w.word] && !usedDesc[w.word] &&
				(strings.Contains(lowerName, w.word) || strings.Contains(lowerDesc, w.word)):
				usedDesc[w.word] = true
				text += vibeDescWeight
				addHit(w.word)
			}
		}
	}
	if slices.Contains(an.kinds, lowerKind) {
		text += vibeKindWeight
	}
	if text > vibeMaxTextBonus {
		text = vibeMaxTextBonus
	}
	score := vibeBaseScore + text + recommendOccasionBonus(p, occasionTags, an.occasions)
	if vc.Vintage > 0 && p.VintageYear == vc.Vintage {
		score += vibeVintageBonus
	}
	for _, ex := range vc.Excluded {
		if tagSet[ex] {
			score -= vibeExcludePenalty
		}
	}
	if score < 0 {
		score = 0
	}

	return score, hits
}

// recommendOccasionBonus adds vibeOccasionWeight when the product matches an
// explicit occasion tag, or vibeImpliedWeight when it matches an occasion
// implied by the vibe text. Occasions boost instead of filtering.
func recommendOccasionBonus(p store.Product, occasionTags, implied []string) float64 {
	loweredTags := make([]string, len(p.Tags))
	for i, tg := range p.Tags {
		loweredTags[i] = strings.ToLower(tg)
	}
	loweredDesc := strings.ToLower(p.Description)
	matches := func(want string) bool {
		return slices.Contains(loweredTags, want) || strings.Contains(loweredDesc, want)
	}
	explicit := map[string]bool{}
	for _, ot := range occasionTags {
		lot := strings.ToLower(strings.TrimSpace(ot))
		if lot == "" {
			continue
		}
		explicit[lot] = true
		// Explicit tags go through the dictionary too, so a Russian
		// "день рождения" implies celebration/gift/party.
		sub := vibeExpand(ot)
		for _, t := range sub.tags {
			explicit[strings.ToLower(t)] = true
		}
		for _, o := range sub.occasions {
			explicit[strings.ToLower(o)] = true
		}
	}
	for want := range explicit {
		if matches(want) {
			return vibeOccasionWeight
		}
	}
	for _, o := range implied {
		lo := strings.ToLower(o)
		if explicit[lo] {
			continue
		}
		if slices.Contains(loweredTags, lo) {
			return vibeImpliedWeight
		}
	}

	return 0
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

// recommendReason names why the product matched the request. Tags are
// sorted and phrases are deduplicated against them, so equal scores
// always render the same string.
func recommendReason(sc recommendScored, occasionTags, preferredKind []string) string {
	reason := ""
	if len(sc.hits) > 0 {
		hits := slices.Sorted(slices.Values(sc.hits))
		reason = "matches " + strings.Join(hits, ", ")
		hitSet := map[string]bool{}
		for _, h := range hits {
			hitSet[h] = true
		}
		var novel []string
		for _, ph := range sc.phrases {
			if ph == "" || hitSet[strings.ToLower(ph)] || slices.Contains(novel, ph) {
				continue
			}
			novel = append(novel, ph)
		}
		slices.Sort(novel)
		if len(novel) > 0 {
			reason += " (" + strings.Join(novel, ", ") + ")"
		}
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

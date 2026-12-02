package gateway

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

// handleRecommend serves POST /v1/vibe/recommendations.
//
// Fallback chain (provably non-empty while the catalog is non-empty):
//  1. vector+dict blend — vibeVectorScores returns nil when TEI is down,
//     leaving dict-only rule scores, so ranking never fails hard;
//  2. dict/keyword scoring with the requested kind/price filters;
//  3. same scoring with kind/price filters dropped (occasion/popular default);
//  4. unscored catalog head ("популярный выбор") when even scoring
//     filters exclude everything. The empty store stays empty-with-hint
//     (pinned by TestRecommendEmptyStore).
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
	vecScores := s.vibeVectorScores(r.Context(), body.VibeText, limit)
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
		vecScores,
	)
	if len(ranked) == 0 && len(products) > 0 {
		// Chain link 3: drop the kind/price filters, keep scoring.
		ranked = rankRecommendations(
			products,
			words,
			body.OccasionTags,
			nil,
			0,
			limit,
			vc,
			vecScores,
		)
	}
	if len(ranked) == 0 && len(products) > 0 {
		// Chain link 4: unscored catalog head, always non-empty here.
		ranked = popularDefault(products, limit)
	}
	items := recommendItems(ranked, body.OccasionTags, body.PreferredKind)
	resp := map[string]any{"items": items, "request_id": uuid.NewString()}
	if len(ranked) == 0 {
		resp["hint"] = "попробуйте другое настроение, например: сухое красное для свидания"
	}
	writeJSON(w, http.StatusOK, resp)
}

// vibeVectorScores embeds the query and returns cosine similarities by
// product id. Any failure (no embedder, store without vectors, TEI down)
// yields nil and the request silently falls back to dict-only ranking.
func (s *Server) vibeVectorScores(ctx context.Context, query string, limit int) map[string]float64 {
	if s.VibeEmbedder == nil {
		return nil
	}
	st, ok := s.Store.(vibe.EmbeddingStore)
	if !ok {
		return nil
	}
	vecs, err := s.VibeEmbedder.Embed(ctx, []string{query})
	if err != nil || len(vecs) != 1 {
		return nil
	}
	fetch := max(limit*5, 50)
	sims, err := st.SimilarProducts(ctx, vecs[0], min(fetch, 200))
	if err != nil {
		return nil
	}
	out := make(map[string]float64, len(sims))
	for _, sm := range sims {
		out[sm.ProductID] = vibe.CosineSim(sm.Distance)
	}

	return out
}

// refreshVibeEmbedding re-indexes one product after a write. Best effort:
// failures never fail the admin request (dict-only mode keeps serving).
func (s *Server) refreshVibeEmbedding(ctx context.Context, productID string) {
	if s.VibeEmbedder == nil {
		return
	}
	st, ok := s.Store.(vibe.ProductStore)
	if !ok {
		return
	}
	_ = vibe.RefreshProduct(ctx, s.VibeEmbedder, st, productID)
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
// vecScores maps product ids to query cosine similarity; when non-nil the
// final score is the vector/dict blend, otherwise the raw rule score.
func rankRecommendations(
	products []store.Product,
	words, occasionTags, preferredKind []string,
	priceCap int64,
	limit int,
	vc vibeConstraints,
	vecScores map[string]float64,
) []recommendScored {
	an := vibeAnalyzeWords(words)
	maxPrice := priceCap
	if vc.MaxPrice > 0 && (maxPrice == 0 || vc.MaxPrice < maxPrice) {
		maxPrice = vc.MaxPrice
	}
	ranked := []recommendScored{}
	for _, p := range products {
		if len(preferredKind) > 0 && !slices.Contains(preferredKind, p.Kind) {
			continue
		}
		if maxPrice > 0 && p.PriceMinor > maxPrice {
			continue
		}
		// Unknown ABV passes the strength filter (honest skip).
		if vc.MinAbv > 0 && p.AbvBp != 0 && p.AbvBp < vc.MinAbv {
			continue
		}
		raw, hits := scoreRecommendProduct(p, an, occasionTags, vc)
		score := raw
		if vecScores != nil {
			score = vibe.BlendScores(vecScores[p.ID], raw)
		}
		ranked = append(
			ranked,
			recommendScored{p: p, score: score, hits: hits, phrases: an.phrases},
		)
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

// popularDefault is fallback-chain link 4: the catalog head at base score,
// rendered as "популярный выбор". Callers only reach it with a non-empty
// catalog, so it always returns a non-empty list.
func popularDefault(products []store.Product, limit int) []recommendScored {
	out := make([]recommendScored, 0, limit)
	for _, p := range products {
		if len(out) >= limit {
			break
		}
		out = append(out, recommendScored{p: p, score: vibeBaseScore, hits: nil, phrases: nil})
	}

	return out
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
	sc := newVibeWordScorer(tagSet, lowerName, lowerDesc)
	text := 0.0
	for _, w := range an.words {
		text += sc.scoreWord(w)
	}
	hits := sc.hits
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
		switch {
		case tagSet[ex]:
			score -= vibeExcludePenalty
		case strings.Contains(lowerName, ex) || strings.Contains(lowerDesc, ex):
			score -= vibeExcludeDescPenalty
		}
	}
	if score < 0 {
		score = 0
	}

	return score, hits
}

// vibeWordScorer matches one product's fields word by word, counting every
// catalog tag at most once.
type vibeWordScorer struct {
	tagSet    map[string]bool
	lowerName string
	lowerDesc string
	usedTag   map[string]bool
	usedDesc  map[string]bool
	seen      map[string]bool
	hits      []string
}

func newVibeWordScorer(tagSet map[string]bool, lowerName, lowerDesc string) *vibeWordScorer {
	return &vibeWordScorer{
		tagSet: tagSet, lowerName: lowerName, lowerDesc: lowerDesc,
		usedTag: map[string]bool{}, usedDesc: map[string]bool{}, seen: map[string]bool{}, hits: nil,
	}
}

func (s *vibeWordScorer) addHit(tag string) {
	if !s.seen[tag] {
		s.seen[tag] = true
		s.hits = append(s.hits, tag)
	}
}

// scoreWord returns one query word's best unused match (tag beats
// name/description) plus a small bonus per extra unused tag. Words the
// dictionary misses fall back to a raw substring match; words with an
// expansion never reach it, so nothing is ever counted twice.
func (s *vibeWordScorer) scoreWord(w vibeWordExp) float64 {
	score := 0.0
	primary := false
	for _, t := range w.tags {
		lt := strings.ToLower(t)
		switch {
		case s.tagSet[lt] && !s.usedTag[lt]:
			s.usedTag[lt] = true
			if !primary {
				primary = true
				score += vibeTagWeight
			} else {
				score += vibeExtraTagWeight
			}
			s.addHit(lt)
		case !primary && !s.usedTag[lt] && !s.usedDesc[lt] &&
			(strings.Contains(s.lowerName, lt) || strings.Contains(s.lowerDesc, lt)):
			s.usedDesc[lt] = true
			primary = true
			score += vibeDescWeight
			s.addHit(lt)
		}
	}
	if primary || len(w.tags) > 0 || len([]rune(w.word)) < 3 {
		return score
	}
	switch {
	case s.tagSet[w.word] && !s.usedTag[w.word]:
		s.usedTag[w.word] = true
		score += vibeTagWeight
		s.addHit(w.word)
	case !s.usedTag[w.word] && !s.usedDesc[w.word] &&
		(strings.Contains(s.lowerName, w.word) || strings.Contains(s.lowerDesc, w.word)):
		s.usedDesc[w.word] = true
		score += vibeDescWeight
		s.addHit(w.word)
	}

	return score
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

// vibeTagRU renders catalog tag slugs in Russian for user-facing reasons.
// Tags outside the map (e.g. future catalog values) fall back to the raw
// slug so the reason is never blank.
//
//nolint:gochecknoglobals,goconst // Lookup table, never mutated.
var vibeTagRU = map[string]string{
	"aged": "выдержанное", "aperitif": "аперитив", "apple": "яблоко",
	"bar": "бар", "bbq": "барбекю", "beer": "пиво", "bitter": "горькое",
	"brut": "брют", "celebration": "праздник", "champagne": "шампанское",
	"cherry": "вишня", "cider": "сидр", "citrus": "цитрус",
	"classic": "классика", "cocktail": "коктейль", "coffee": "кофе",
	"collector": "коллекционное", "craft": "крафтовое", "cream": "сливочное",
	"crisp": "свежее", "dark": "тёмное", "dessert": "десерт",
	"digestif": "дижестив", "dinner": "ужин", "dry": "сухое",
	"evening": "вечер", "festive": "праздничное", "fish": "рыба",
	"friends": "друзья", "fruity": "фруктовое", "gift": "подарок",
	"herbal": "травяное", "holiday": "праздник", "hoppy": "хмелевое",
	"intense": "насыщенное", "ipa": "IPA", "lager": "лагер",
	"light": "лёгкое", "liqueur": "ликёр", "low-alcohol": "слабоалкогольное",
	"malty": "солодовое", "neat": "чистый вкус", "oak": "дубовое",
	"party": "вечеринка", "pear": "груша", "picnic": "пикник",
	"premium": "премиум", "prosecco": "просекко", "red": "красное",
	"refreshing": "освежающее", "reserve": "резерв", "rose": "розовое",
	"sipping": "для смакования", "smooth": "мягкое", "soft": "нежное",
	"sparkling": "игристое", "spirits": "крепкий алкоголь",
	"strong": "крепкое", "summer": "лето", "sweet": "сладкое",
	"toast": "тост", "wedding": "свадьба", "wheat": "пшеничное",
	"white": "белое", "wine": "вино", "winter": "зима",
}

// vibeKindRU renders product kind slugs in Russian. Unknown kinds fall back
// to the raw slug.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeKindRU = map[string]string{
	"wine": "вино", "beer": "пиво", "spirits": "крепкий алкоголь",
	"liqueur": "ликёр", "champagne": "шампанское", "cider": "сидр",
}

// vibeOccasionRU renders occasion slugs in Russian. The occasions API serves
// date/party/gift slugs; catalog occasion tags reuse the tag table.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeOccasionRU = map[string]string{
	"date": "свидание", "party": "вечеринка", "gift": "подарок",
}

// vibeRULabel resolves a tag slug to its Russian label.
func vibeRULabel(tag string) string {
	if ru, ok := vibeTagRU[tag]; ok {
		return ru
	}

	return tag
}

// vibeRUOccasion resolves an occasion slug to its Russian label.
func vibeRUOccasion(tag string) string {
	if ru, ok := vibeOccasionRU[tag]; ok {
		return ru
	}

	return vibeRULabel(tag)
}

// vibeRUKind resolves a kind slug to its Russian label.
func vibeRUKind(kind string) string {
	if ru, ok := vibeKindRU[kind]; ok {
		return ru
	}

	return kind
}

// recommendReason names why the product matched the request. Tags are
// sorted and phrases are deduplicated against them, so equal scores
// always render the same string. The text is Russian: tag and kind slugs
// render through the RU label tables, query phrases stay verbatim.
func recommendReason(sc recommendScored, occasionTags, preferredKind []string) string {
	reason := ""
	if len(sc.hits) > 0 {
		hits := slices.Sorted(slices.Values(sc.hits))
		ru := make([]string, 0, len(hits))
		for _, h := range hits {
			ru = append(ru, vibeRULabel(h))
		}
		reason = "подходит: " + strings.Join(ru, ", ")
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
		ru := make([]string, 0, len(occasionTags))
		for _, o := range occasionTags {
			ru = append(ru, vibeRUOccasion(o))
		}
		if reason != "" {
			reason += " • "
		}
		reason += "повод: " + strings.Join(ru, ", ")
	}
	if len(preferredKind) > 0 {
		if reason != "" {
			reason += " • "
		}
		reason += vibeRUKind(sc.p.Kind)
	}
	if reason == "" {
		reason = "популярный выбор"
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

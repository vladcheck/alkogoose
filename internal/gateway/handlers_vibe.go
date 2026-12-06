package gateway

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/vladcheck/alkogoose/internal/store"
	"github.com/vladcheck/alkogoose/internal/vibe"
)

// handleRecommend serves POST /v1/vibe/recommendations.
//
//nolint:gocognit,gocyclo,funlen,maintidx // Request pipeline stages share one handler by design.
func (s *Server) handleRecommend(w http.ResponseWriter, r *http.Request) {
	var body struct {
		VibeText      string   `json:"vibe_text"`
		ShopID        string   `json:"shop_id"`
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
	shops := s.Store.ListShops()
	var shop *store.Shop
	if body.ShopID != "" {
		for i := range shops {
			if shops[i].ID == body.ShopID {
				shop = &shops[i]

				break
			}
		}
		if shop == nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "unknown shop_id")

			return
		}
	} else if len(shops) > 0 {
		shop = &shops[0]
	}
	text, scoped, scopeIssue := parseVibeScoped(body.VibeText)
	words, intent, vc, issue := parseVibeLanguage(text)
	if scopeIssue != "" {
		issue = scopeIssue
	}
	bounds := scoped.global.bounds
	for i, word := range words {
		if word == vibeEveningRU || word == "вечером" {
			words[i] = vibeEveningTag
		}
	}
	if intent.context == vibeCinema {
		words = append(words, vibeEveningTag)
	}
	if intent.context == vibePicnicRU {
		words = append(words, vibePicnicRU)
	}
	if strings.Contains(strings.ToLower(body.VibeText), "приглуш") {
		filtered := words[:0]
		for _, word := range words {
			if !strings.HasPrefix(word, "свет") {
				filtered = append(filtered, word)
			}
		}
		words = filtered
	}
	applyVibePreferredKinds(&intent, body.PreferredKind)
	priceCap := recommendPriceCap(body.MaxPrice, body.Budget)
	if priceCap > 0 {
		bounds.add(priceCap, false, false)
	}
	if vc.MaxPrice > 0 {
		bounds.add(vc.MaxPrice, false, false)
		vc.MaxPrice = 0
	}
	summary := append(intent.summary(vc), bounds.summary()...)
	resp := map[string]any{"items": []any{}, "request_id": uuid.NewString(), "summary": summary}
	if shop != nil {
		resp["shop"] = map[string]string{"id": shop.ID, "name": shop.Name}
	}
	if issue != "" {
		writeVibeNoMatch(w, resp, issue)

		return
	}
	if issue = bounds.issue(); issue != "" {
		writeVibeNoMatch(w, resp, issue)

		return
	}
	var productFilter store.ProductFilter
	products, _ := s.Store.ListProducts(productFilter, 1, 1000)
	quantities := map[string]int{}
	if shop != nil {
		if batch, ok := s.Store.(interface {
			StockByShop(shopID string) (map[string]int, error)
		}); ok {
			var err error
			quantities, err = batch.StockByShop(shop.ID)
			if err != nil {
				writeErr(w, http.StatusServiceUnavailable, "unavailable", "stock unavailable")

				return
			}
		} else {
			for _, p := range products {
				quantities[p.ID] = s.Store.StockOf(p.ID, shop.ID)
			}
		}
	}
	candidates := make([]store.Product, 0, len(products))
	hasEligibleEvidence := false
	for _, p := range products {
		p = normalizeVibeProduct(p)
		if !bounds.matches(p) || !intent.matchesNormalized(p, vc) || !scoped.matches(p) {
			continue
		}
		hasEligibleEvidence = true
		if !p.InStock || (shop != nil && quantities[p.ID] <= 0) {
			continue
		}
		candidates = append(candidates, p)
	}
	if len(candidates) == 0 {
		message := "По этим условиям ничего не нашлось в выбранном магазине."
		if scoped.strengthConstrained() && !hasEligibleEvidence {
			message = "В выбранном магазине не найдено доступных товаров с подтверждённой крепостью по вашему запросу."
		}
		writeVibeNoMatch(w, resp, message)

		return
	}
	limit := recommendLimit(body.Limit)
	vectorCtx, cancel := context.WithTimeout(r.Context(), 800*time.Millisecond)
	defer cancel()
	vec := s.vibeVectorScores(vectorCtx, body.VibeText, limit)
	ranked := rankRecommendations(
		candidates,
		words,
		body.OccasionTags,
		intent.kinds,
		vc.MaxPrice,
		len(candidates),
		vc,
		vec,
	)
	ranked = rankVibeScenes(ranked, body.VibeText)
	if scoped.strengthConstrained() {
		for start := 0; start < len(ranked); {
			end := start + 1
			for end < len(ranked) && ranked[end].score == ranked[start].score {
				end++
			}
			slices.SortStableFunc(ranked[start:end], func(a, b recommendScored) int {
				_, ah, ak := a.p.StrengthInterval()
				_, bh, bk := b.p.StrengthInterval()
				if ak && ah == 0 && (!bk || bh != 0) {
					return -1
				}
				if bk && bh == 0 && (!ak || ah != 0) {
					return 1
				}

				return 0
			})
			start = end
		}
	}
	grounded := filterVibeRelevant(ranked, intent, body.OccasionTags)
	ranked = s.selectVibeRecommendations(
		r.Context(),
		body.VibeText,
		ranked,
		grounded,
		vec,
		limit,
		scoped.strengthConstrained(),
	)
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}
	items := make([]any, 0, len(ranked))
	for _, result := range ranked {
		card := toCard(result.p)
		if shop != nil {
			card["in_stock"] = true
			card["stock_qty"] = quantities[result.p.ID]
		}
		if result.p.AbvBp > 0 {
			card["abv_bp"] = result.p.AbvBp
		}
		if result.p.VolumeMl > 0 {
			card["volume_ml"] = result.p.VolumeMl
		}
		items = append(
			items,
			map[string]any{
				"card":   card,
				"score":  result.score,
				"reason": intent.reason(result, body.OccasionTags),
			},
		)
	}
	resp["items"] = items
	if len(items) == 0 {
		writeVibeNoMatch(w, resp, "По этим условиям ничего не нашлось. Попробуйте изменить запрос.")

		return
	}
	resp["status"] = "matched"
	writeJSON(w, http.StatusOK, resp)
}

func writeVibeNoMatch(w http.ResponseWriter, resp map[string]any, message string) {
	resp["status"] = "no_match"
	resp["message"] = message
	resp["hint"] = message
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

// EnsureVibeIndexed backfills the vectors when the table is empty so a
// fresh volume never serves dict-only ranking; returns indexed count.
// Retries attempts times waiting interval between tries: TEI may still
// be downloading the model when the gateway boots.
func (s *Server) EnsureVibeIndexed(
	ctx context.Context,
	attempts int,
	interval time.Duration,
) (int, error) {
	if s.VibeEmbedder == nil {
		return 0, nil
	}
	es, ok := s.Store.(vibe.EmbeddingStore)
	if !ok {
		return 0, nil
	}
	if attempts < 1 {
		attempts = 1
	}
	var err error
	for i := range attempts {
		var n int
		n, err = es.CountProductEmbeddings(ctx)
		if err == nil {
			if n > 0 {
				return 0, nil
			}
			var indexed int
			indexed, err = vibe.ReindexCatalog(ctx, s.VibeEmbedder, s.Store, es, 32)
			if err == nil {
				return indexed, nil
			}
		}
		if i+1 < attempts {
			select {
			case <-ctx.Done():

				return 0, ctx.Err()
			case <-time.After(interval):
			}
		}
	}

	return 0, err
}

// refreshVibeEmbedding re-indexes one product after a write. Callers
// decide the failure policy: admin writes ignore the error (dict-only
// mode keeps serving), the catalog consumer retries via redelivery.
func (s *Server) refreshVibeEmbedding(ctx context.Context, productID string) error {
	if s.VibeEmbedder == nil {
		return nil
	}
	st, ok := s.Store.(vibe.ProductStore)
	if !ok {
		return nil
	}

	return vibe.RefreshProduct(ctx, s.VibeEmbedder, st, productID)
}

type recommendScored struct {
	p           store.Product
	score       float64
	hits        []string
	phrases     []string
	scene       int
	sceneReason string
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
	// vibeStrongBonus rewards a strength-tagged product when the query itself
	// asks for strength (крепкое, согревающее, strong, ...). Strength words
	// would otherwise tie with season words (согревающее shares [strong,
	// winter] with winter-only beers) and lose the SKU tie-break, so the
	// bonus applies only then: queries without a strength word score exactly
	// as before.
	vibeStrongBonus = 0.1
)

// recommendLimit clamps the requested result count to the [1, 50] window.
func recommendLimit(limit int) int {
	if limit <= 0 {
		return 3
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
			recommendScored{
				p:           p,
				score:       score,
				hits:        hits,
				phrases:     an.phrases,
				scene:       0,
				sceneReason: "",
			},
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
	ranked = vibeDiversify(ranked)
	if len(ranked) > limit {
		ranked = ranked[:limit]
	}

	return ranked
}

// vibeMaxPerLine caps same-line products (brand + kind) in the final list
// so score ties on near-identical variants cannot fill the whole top-N.
// The top-1 never moves; skipped items backfill the tail in score order.
const vibeMaxPerLine = 2

func vibeDiversify(ranked []recommendScored) []recommendScored {
	seen := make(map[string]int, len(ranked))
	out := make([]recommendScored, 0, len(ranked))
	var deferred []recommendScored
	for _, r := range ranked {
		key := strings.ToLower(r.p.Brand) + "\x00" + strings.ToLower(r.p.Kind)
		if seen[key] >= vibeMaxPerLine {
			deferred = append(deferred, r)

			continue
		}
		seen[key]++
		out = append(out, r)
	}

	return append(out, deferred...)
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
	if vibeWantsStrength(an) && tagSet["strong"] {
		score += vibeStrongBonus
	}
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

// vibeWantsStrength reports whether the analyzed query mentions strength.
// Strength expansions (крепкое, согревающее, strong, ...) are the only
// trigger for vibeStrongBonus, so season-only queries never see it.
func vibeWantsStrength(an vibeAnalyzed) bool {
	for _, w := range an.words {
		if slices.Contains(w.tags, "strong") {
			return true
		}
	}

	return false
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

// vibeEditionWords are synthetic marketing-edition tokens baked into
// product names (Premium/Reserve/Classic/Export/Original/Special/…,
// kept in sync with the seed catalog editions). They score only through
// catalog tags, never as raw name/description substrings: otherwise every
// "Premium" beer outranks premium-tagged spirits on gift queries, and a
// phrase-covered word (e.g. начальнику in "подарок начальнику") double-dips
// the same name token. Flavor words (dry, honey, coffee, …) and occasion
// words (celebration, holiday, …) are deliberately absent so they keep
// matching names; tag hits are unaffected.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeEditionWords = map[string]bool{
	"premium": true, "reserve": true, "classic": true, "classico": true,
	"original": true, "export": true, "special": true, "limited": true,
	"edition": true, "platinum": true, "prestige": true, "imperial": true,
}

// vibeIsEditionWord reports whether a lowercased token is synthetic edition
// vocabulary that must not match product names/descriptions.
func vibeIsEditionWord(lower string) bool {
	return vibeEditionWords[lower]
}

// scoreWord returns one query word's best unused match (tag beats
// name/description) plus a small bonus per extra unused tag, including a
// name/description hit on a further tag: a product named by the queried
// style (mezcal, sherry) outranks a tag-only tie. Words the dictionary
// misses fall back to a raw substring match; words with an expansion never
// reach it, so nothing is ever counted twice.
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
		case !s.usedTag[lt] && !s.usedDesc[lt] && !vibeIsEditionWord(lt) &&
			(strings.Contains(s.lowerName, lt) || strings.Contains(s.lowerDesc, lt)):
			s.usedDesc[lt] = true
			if !primary {
				primary = true
				score += vibeDescWeight
			} else {
				score += vibeExtraTagWeight
			}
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
	case !s.usedTag[w.word] && !s.usedDesc[w.word] && !vibeIsEditionWord(w.word) &&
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
	"classic": "классика", "clean": "чистое", "cocktail": "коктейль", "coffee": "кофе",
	"collector": "коллекционное", "craft": "крафтовое", "cream": "сливочное",
	"crisp": "свежее", "dark": "тёмное", "dessert": "десерт",
	"digestif": "дижестив", "dinner": "ужин", "dry": "сухое",
	"evening": "вечер", "festive": "праздничное", "fish": "рыба",
	"friends": "друзья", "fruity": "фруктовое", "gift": "подарок",
	"herbal": "травяное", "holiday": "праздник", "honey": "медовое",
	"hoppy": "хмелевое", "ice": "лёд",
	"intense": "насыщенное", "ipa": "IPA", "lager": "лагер",
	"light": "лёгкое", "lime": "лайм", "liqueur": "ликёр", "low-alcohol": "слабоалкогольное",
	"malty": "солодовое", "molasses": "патока", "neat": "чистый вкус", "oak": "дубовое",
	"party": "вечеринка", "pear": "груша", "peat": "торфяное", "picnic": "пикник",
	"premium": "премиум", "prosecco": "просекко", "red": "красное",
	"refreshing": "освежающее", "reserve": "резерв", "rose": "розовое",
	"salt": "соль", "shot": "шот",
	"sipping": "для смакования", "smoke": "дымное", "smooth": "мягкое", "soft": "нежное",
	"semi-dry": "полусухое", "semi-sweet": "полусладкое",
	"sparkling": "игристое", "spirits": "крепкий алкоголь",
	"strong": "крепкое", "summer": "лето", "sushi": "суши", "sweet": "сладкое",
	"stout": "стаут", "porter": "портер", "ale": "эль",
	"toast": "тост", "tropical": "тропическое", "wedding": "свадьба", "wheat": "пшеничное",
	"weissbier": "вайсбир", "white": "белое", "wine": "вино", "winter": "зима",
	"agave": "агава",
}

// vibeKindRU renders product kind slugs in Russian. Unknown kinds fall back
// to the raw slug.
//
//nolint:gochecknoglobals,goconst // Lookup table, never mutated.
var vibeKindRU = map[string]string{
	"wine": "вино", "beer": "пиво", "spirits": "крепкий алкоголь",
	"liqueur": "ликёр", "champagne": "шампанское", "cider": "сидр",
	"whiskey": "виски", "vodka": "водка", "cognac": "коньяк",
	"rum": "ром", "gin": "джин", "tequila": "текила",
	"vermouth": "вермут", "sake": "саке", "mead": "медовуха",
	"bitter": "биттер",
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
//
//nolint:unparam // Tests pin reason text; prod formats reasons via intent.reason.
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

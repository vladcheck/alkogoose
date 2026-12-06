package gateway

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/vladcheck/alkogoose/internal/productfacts"
	"github.com/vladcheck/alkogoose/internal/store"
)

var vibeStrengthLimit = regexp.MustCompile(
	`(?i)(?:не\s+(?:крепче|больше|выше|более)|до|максимум|слабее|от|крепче|не\s+меньше)\s*(\d{1,2}(?:[.,]\d+)?)\s*(?:%|°|градус(?:ов|а)?|процент(?:ов|а)?)`,
)

const (
	vibeCinema     = "кино дома"
	vibeFriends    = "с друзьями"
	vibeEveningRU  = "вечер"
	vibeEveningTag = "evening"
	vibePicnicRU   = "пикник"
	vibeDinnerRU   = "ужин"
	vibeDateRU     = "свидание"
	vibePartyRU    = "вечеринка"
	vibeWine       = "wine"
	vibeBeer       = "beer"
	vibeChampagne  = "champagne"
	vibeCider      = "cider"
	vibeLiqueur    = "liqueur"
	vibeSpirits    = "spirits"
	vibeWhiskey    = "whiskey"
	vibeVodka      = "vodka"
	vibeCognac     = "cognac"
	vibeRum        = "rum"
	vibeGin        = "gin"
	vibeTequila    = "tequila"
	vibeVermouth   = "vermouth"
	vibeSake       = "sake"
	vibeMead       = "mead"
	vibeBitter     = "bitter"
	vibeRumRU      = "ром"
	vibeWhite      = "white"
	vibeDry        = "dry"
	vibeSweet      = "sweet"
)

type vibeIntent struct {
	branches                                 []vibeIntent
	kinds, excludedKinds, required, excluded []string
	subtypes, excludedSubtypes               []string
	fortified, excludedFortified             []string
	beerStyle, excludedBeerStyle             string
	context                                  string
	noMatchingKind                           bool
}

func extractVibeIntent(text string, vc *vibeConstraints) vibeIntent {
	lower := strings.ToLower(strings.ReplaceAll(text, "ё", "е"))
	// The tokenizer drops currency symbols, so replace them with a currency word.
	// Prices are parsed again to handle a bare "1500 ₽".
	_, parsed := vibeParseQuery(
		vibeStrengthLimit.ReplaceAllString(strings.ReplaceAll(lower, "₽", " рублей"), " "),
	)
	if parsed.MaxPrice > 0 && (vc.MaxPrice == 0 || parsed.MaxPrice < vc.MaxPrice) {
		vc.MaxPrice = parsed.MaxPrice
	}
	parseVibeStrengthLimits(lower, vc)
	toks := vibeSplit(lower)
	intent := parseVibeTerms(toks)
	intent.beerStyle, intent.excludedBeerStyle = explicitBeerStyle(toks)
	parseFactTerms(toks, &intent)
	if strings.Contains(lower, "фильм") || strings.Contains(lower, "кино") ||
		strings.Contains(lower, "дожд") {
		intent.context = vibeCinema
	}
	if strings.Contains(lower, vibePicnicRU) || strings.Contains(lower, "террас") ||
		strings.Contains(lower, "природ") {
		intent.context = vibePicnicRU
	}
	if intent.context == "" {
		switch {
		case strings.Contains(lower, vibeDinnerRU):
			intent.context = vibeDinnerRU
		case strings.Contains(lower, "свидани"):
			intent.context = vibeDateRU
		case strings.Contains(lower, "вечеринк"):
			intent.context = vibePartyRU
		case strings.Contains(lower, "друзь"):
			intent.context = vibeFriends
		}
	}

	return intent
}

func parseVibeStrengthLimits(text string, vc *vibeConstraints) {
	for _, match := range vibeStrengthLimit.FindAllStringSubmatch(text, -1) {
		n, _ := strconv.ParseFloat(strings.ReplaceAll(match[1], ",", "."), 64)
		bp := int(n*100 + .5)
		if bp <= 0 || bp > 10000 {
			continue
		}
		if strings.HasPrefix(match[0], "от") || strings.HasPrefix(match[0], "крепче") ||
			strings.HasPrefix(match[0], "не меньше") {
			vc.MinAbv = max(vc.MinAbv, bp)
		} else if vc.MaxAbv == 0 ||
			bp < vc.MaxAbv {
			vc.MaxAbv = bp
		}
	}
}

// vibeSubtypeKinds admits the dedicated new kinds next to the generic
// spirits shelf: a "виски" query matches both SPIRIT- and WHIS-kind cards.
// The spirits rows keep their dictionary kind bonus, so the golden top-1
// order from the 200-product catalog does not move.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeSubtypeKinds = map[string][]string{
	"whisky":  {vibeSpirits, vibeWhiskey},
	"vodka":   {vibeSpirits, vibeVodka},
	"cognac":  {vibeSpirits, vibeCognac},
	"rum":     {vibeSpirits, vibeRum},
	"gin":     {vibeSpirits, vibeGin},
	"tequila": {vibeSpirits, vibeTequila},
}

// vibeTermNegated reports whether toks[i] is negated: preceded by не/без
// or a dislike verb ("ненавижу X"), optionally through a link verb
// ("не люблю X"). Intensifiers between the leader and the word stay
// transparent ("не очень X").
//
//nolint:goconst // Negation particles mirror request vocabulary.
func vibeTermNegated(toks []string, i int) bool {
	j := i - 1
	for j >= 0 && vibeIntensifiers[toks[j]] {
		j--
	}
	if j < 0 {
		return false
	}
	if toks[j] == "без" || toks[j] == "не" || vibeDislikeVerbs[toks[j]] {
		return true
	}
	if !vibeLinkVerbs[toks[j]] {
		return false
	}
	j--
	for j >= 0 && vibeIntensifiers[toks[j]] {
		j--
	}

	return j >= 0 && (toks[j] == "без" || toks[j] == "не")
}

func parseVibeTerms(toks []string) vibeIntent {
	var intent vibeIntent
	kinds := map[string][]string{
		"вин":      {vibeWine},
		"пив":      {vibeBeer},
		"сидр":     {vibeCider},
		"шампан":   {vibeChampagne},
		"игрист":   {vibeChampagne},
		"просекко": {vibeChampagne},
		"ликер":    {vibeLiqueur},
		"виски":    {vibeSpirits, vibeWhiskey},
		"водк":     {vibeSpirits, vibeVodka},
		"коньяк":   {vibeSpirits, vibeCognac},
		vibeRumRU:  {vibeSpirits, vibeRum},
		"джин":     {vibeSpirits, vibeGin},
		"текил":    {vibeSpirits, vibeTequila},
		"мескаль":  {vibeTequila},
		"саке":     {vibeSake},
		"медовух":  {vibeMead},
		"биттер":   {vibeBitter},
		"бальзам":  {vibeLiqueur, vibeBitter},
		"настойк":  {vibeLiqueur, vibeBitter},
		vibeWine:   {vibeWine},
		vibeBeer:   {vibeBeer},
		vibeCider:  {vibeCider},
		"sake":     {vibeSake},
		"mead":     {vibeMead},
	}
	for i, t := range toks {
		neg := vibeTermNegated(toks, i)
		if subtype := vibeSpiritSubtype(t); subtype != "" {
			if neg {
				intent.excludedSubtypes = append(intent.excludedSubtypes, subtype)
			} else {
				intent.subtypes = append(intent.subtypes, subtype)
				for _, kind := range vibeSubtypeKinds[subtype] {
					if !slices.Contains(intent.kinds, kind) {
						intent.kinds = append(intent.kinds, kind)
					}
				}
			}

			continue
		}
		if subtype := vibeFortifiedSubtype(t); subtype != "" {
			if neg {
				intent.excludedFortified = append(intent.excludedFortified, subtype)
			} else {
				intent.fortified = append(intent.fortified, subtype)
				addVibeKinds(&intent, []string{vibeVermouth}, false)
			}

			continue
		}
		addVibeKind(&intent, kinds, t, neg)
	}

	return intent
}

// vibeFortifiedSubtype recognizes Russian inflections and complete English words.
//
//nolint:goconst // Explicit product vocabulary.
func vibeFortifiedSubtype(word string) string {
	switch {
	case strings.HasPrefix(word, "портвейн"), word == "port", word == "ports":
		return "port"
	case strings.HasPrefix(word, "херес"), word == "sherry":
		return "sherry"
	case strings.HasPrefix(word, "мадер"), word == "madeira":
		return "madeira"
	case strings.HasPrefix(word, "вермут"), word == "vermouth":
		return "vermouth"
	}

	return ""
}

func productFortifiedSubtype(p store.Product) string {
	if p.Kind != vibeVermouth {
		return ""
	}
	for _, word := range vibeSplit(strings.ToLower(strings.ReplaceAll(p.Name, "ё", "е"))) {
		if subtype := vibeFortifiedSubtype(word); subtype != "" {
			return subtype
		}
	}

	return ""
}

func applyVibePreferredKinds(v *vibeIntent, preferred []string) {
	if len(v.branches) > 0 {
		for i := range v.branches {
			applyVibePreferredKinds(&v.branches[i], preferred)
		}

		return
	}
	if len(preferred) == 0 {
		return
	}
	if len(v.kinds) == 0 {
		v.kinds = preferred

		return
	}
	intersection := make([]string, 0, len(v.kinds))
	for _, kind := range v.kinds {
		if slices.Contains(preferred, kind) {
			intersection = append(intersection, kind)
		}
	}
	if len(intersection) == 0 {
		v.noMatchingKind = true

		return
	}
	v.kinds = intersection
}

// vibeSpiritSubtype recognises whole catalog words and common Russian inflections.
//
//nolint:goconst // Terms mirror catalog and request vocabulary.
func vibeSpiritSubtype(word string) string {
	switch {
	case word == "виски", word == "whisky", word == "whiskey", word == "bourbon",
		word == "scotch", word == "malt":
		return "whisky"
	case slices.Contains([]string{"джин", "джина", "джину", "джином", "джине", "gin"}, word):
		return "gin"
	case slices.Contains([]string{"ром", "рома", "рому", "ромом", "роме", "rum"}, word):
		return "rum"
	case slices.Contains([]string{"водка", "водки", "водку", "водкой", "водке", "vodka"}, word):
		return "vodka"
	case slices.Contains([]string{"коньяк", "коньяка", "коньяку", "коньяком", "коньяке", "cognac"}, word):
		return "cognac"
	case slices.Contains([]string{
		"текила", "текилы", "текилу", "текилой", "текиле", "tequila",
		"мескаль", "мескаля", "мескалю", "мескалем", "мескале", "mezcal",
	}, word):
		return "tequila"
	}

	return ""
}

func productSpiritSubtype(p store.Product) string {
	for _, word := range vibeSplit(strings.ToLower(strings.ReplaceAll(p.Name, "ё", "е"))) {
		if subtype := vibeSpiritSubtype(word); subtype != "" {
			return subtype
		}
	}
	for _, tag := range p.Tags {
		if subtype := vibeSpiritSubtype(strings.ToLower(tag)); subtype != "" {
			return subtype
		}
	}

	return ""
}

//nolint:goconst // Terms mirror catalog and request vocabulary.
//nolint:goconst // Product vocabulary.
func explicitBeerStyle(words []string) (string, string) {
	for i, word := range words {
		if !strings.HasPrefix(word, "пив") && word != "beer" && word != "lager" &&
			!strings.HasPrefix(word, "лагер") {
			continue
		}
		for j := max(0, i-2); j < min(len(words), i+3); j++ {
			switch {
			case strings.HasPrefix(words[j], "темн"), words[j] == "dark":
				if j > 0 && (words[j-1] == "без" || words[j-1] == "не") {
					return "", "dark"
				}

				return "dark", ""
			case strings.HasPrefix(words[j], "светл"), words[j] == "light", words[j] == "pale":
				if j > 0 && (words[j-1] == "без" || words[j-1] == "не") {
					return "", "light"
				}

				return "light", ""
			}
		}
	}

	return "", ""
}

func beerStyle(p store.Product) string {
	for _, word := range vibeSplit(strings.ToLower(strings.ReplaceAll(p.Name, "ё", "е"))) {
		switch {
		case strings.HasPrefix(word, "темн"),
			slices.Contains([]string{"dark", "stout", "porter", "dunkel"}, word):
			return "dark"
		case strings.HasPrefix(word, "светл"),
			slices.Contains([]string{"light", "pale", "helles"}, word):
			return "light"
		}
	}
	dark := productHasTag(p, "dark") || productHasTag(p, "темное") || productHasTag(p, "тёмное")
	light := productHasTag(p, "light") || productHasTag(p, "светлое")
	if dark && !light {
		return "dark"
	}
	if light && !dark {
		return "light"
	}

	return ""
}

func addVibeKind(intent *vibeIntent, kinds map[string][]string, word string, neg bool) {
	for prefix, list := range kinds {
		if (prefix == "вин" && strings.HasPrefix(word, "винтаж")) ||
			!strings.HasPrefix(word, prefix) ||
			(prefix == vibeRumRU && word != vibeRumRU && word != "рома" && word != "ромом") {
			continue
		}
		addVibeKinds(intent, list, neg)

		break
	}
}

func addVibeKinds(intent *vibeIntent, list []string, neg bool) {
	for _, kind := range list {
		if neg {
			if !slices.Contains(intent.excludedKinds, kind) {
				intent.excludedKinds = append(intent.excludedKinds, kind)
			}
		} else if !slices.Contains(intent.kinds, kind) {
			intent.kinds = append(intent.kinds, kind)
		}
	}
}

func productHasTag(p store.Product, tag string) bool {
	for _, t := range p.Tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}

	return false
}

func (v vibeIntent) matches(p store.Product, vc vibeConstraints) bool {
	return v.matchesNormalized(normalizeVibeProduct(p), vc)
}

//nolint:gocognit,gocyclo,funlen // Each condition enforces an independent request constraint.
func (v vibeIntent) matchesNormalized(p store.Product, vc vibeConstraints) bool {
	if len(v.branches) > 0 {
		for _, branch := range v.branches {
			if branch.matchesNormalized(p, vc) {
				return true
			}
		}

		return false
	}
	if v.noMatchingKind {
		return false
	}
	if len(v.kinds) > 0 && !slices.Contains(v.kinds, p.Kind) {
		return false
	}
	if slices.Contains(v.excludedKinds, p.Kind) {
		return false
	}
	fortified := productFortifiedSubtype(p)
	if p.Kind == vibeVermouth && len(v.fortified) > 0 && !slices.Contains(v.fortified, fortified) {
		return false
	}
	if fortified != "" && slices.Contains(v.excludedFortified, fortified) {
		return false
	}
	if p.Kind == vibeSpirits && len(v.subtypes) > 0 &&
		!slices.Contains(v.subtypes, productSpiritSubtype(p)) {
		return false
	}
	if slices.Contains(v.excludedSubtypes, productSpiritSubtype(p)) {
		return false
	}
	if p.Kind == vibeBeer && v.beerStyle != "" && beerStyle(p) != v.beerStyle {
		return false
	}
	if p.Kind == vibeBeer && v.excludedBeerStyle != "" && beerStyle(p) == v.excludedBeerStyle {
		return false
	}
	if vc.MaxPrice > 0 && p.PriceMinor > vc.MaxPrice {
		return false
	}
	if vc.MinAbv > 0 && (p.AbvBp == 0 || p.AbvBp < vc.MinAbv) {
		return false
	}
	if vc.MaxAbv > 0 && (p.AbvBp == 0 || p.AbvBp > vc.MaxAbv) {
		return false
	}
	for _, tag := range v.required {
		group, _ := productfacts.Word(tag)
		if (productfacts.Applicable(p.Kind, group) && !productHasTag(p, tag)) ||
			(!productfacts.Applicable(p.Kind, group) && len(v.kinds) == 0) {
			return false
		}
	}

	for _, tag := range append(slices.Clone(v.excluded), vc.Excluded...) {
		if productHasTag(p, tag) || strings.Contains(strings.ToLower(p.Name), tag) {
			return false
		}
	}

	return true
}

//nolint:exhaustruct_v5 // Zero values mark the branchless summary path.
func (v vibeIntent) summary(vc vibeConstraints) []string {
	if len(v.branches) > 0 {
		var out []string
		for _, branch := range v.branches {
			out = append(out, branch.summary(vibeConstraints{})...)
		}

		return append(out, (vibeIntent{}).summary(vc)...)
	}
	out := []string{}
	for _, subtype := range v.fortified {
		out = append(out, fortifiedLabel(subtype))
	}
	for _, subtype := range v.excludedFortified {
		out = append(out, "без: "+fortifiedLabel(subtype))
	}
	for _, subtype := range v.subtypes {
		out = append(out, spiritLabel(subtype))
	}
	for _, subtype := range v.excludedSubtypes {
		out = append(out, "без: "+spiritLabel(subtype))
	}
	if v.beerStyle != "" {
		out = append(out, "пиво: "+vibeRULabel(v.beerStyle))
	}
	for _, k := range v.kinds {
		if len(v.kinds) == 1 &&
			((k == vibeSpirits && len(v.subtypes) > 0) || (k == vibeBeer && v.beerStyle != "") ||
				(k == vibeVermouth && len(v.fortified) > 0)) {
			continue
		}
		out = append(out, vibeRUKind(k))
	}
	for _, t := range v.required {
		out = append(out, vibeRULabel(t))
	}
	for _, k := range v.excludedKinds {
		out = append(out, "без: "+vibeRUKind(k))
	}
	for _, t := range v.excluded {
		out = append(out, "без: "+vibeRULabel(t))
	}
	if vc.MaxPrice > 0 {
		out = append(out, fmt.Sprintf("до %d ₽", vc.MaxPrice/100))
	}
	if vc.MaxAbv > 0 {
		out = append(out, fmt.Sprintf("крепость до %g%%", float64(vc.MaxAbv)/100))
	}
	if vc.MinAbv > 0 {
		out = append(out, fmt.Sprintf("крепость от %g%%", float64(vc.MinAbv)/100))
	}
	if v.context != "" {
		out = append(out, v.context)
	}

	return out
}

//nolint:goconst // User-facing product vocabulary.
func fortifiedLabel(subtype string) string {
	switch subtype {
	case "port":
		return "портвейн"
	case "sherry":
		return "херес"
	case "madeira":
		return "мадера"
	case "vermouth":
		return "вермут"
	}

	return subtype
}

func filterVibeRelevant(
	ranked []recommendScored,
	v vibeIntent,
	occasions []string,
) []recommendScored {
	out := make([]recommendScored, 0, len(ranked))
	for _, r := range ranked {
		if r.scene > 0 || len(v.branches) > 0 || len(v.kinds) > 0 || len(v.required) > 0 ||
			len(r.hits) > 0 ||
			recommendOccasionBonus(r.p, occasions, nil) > 0 {
			out = append(out, r)
		}
	}

	return out
}

func spiritLabel(subtype string) string {
	switch subtype {
	case "whisky":
		return "виски"
	case "gin":
		return "джин"
	case "rum":
		return "ром"
	case "vodka":
		return "водка"
	case "cognac":
		return "коньяк"
	case "tequila":
		return "текила"
	}

	return subtype
}

//nolint:goconst,gocognit,funlen,gocyclo,exhaustruct_v5 // Terms mirror catalog and request vocabulary; zero constraints mark branch checks.
func (v vibeIntent) reason(r recommendScored, occasions []string) string {
	for _, branch := range v.branches {
		if branch.matchesNormalized(r.p, vibeConstraints{}) {
			return branch.reason(r, occasions)
		}
	}
	if r.sceneReason != "" {
		return r.sceneReason
	}
	if subtype := productFortifiedSubtype(r.p); len(v.fortified) > 0 && subtype != "" {
		return "Вид напитка: " + fortifiedLabel(subtype)
	}
	if subtype := productSpiritSubtype(r.p); len(v.subtypes) > 0 && subtype != "" {
		return "Вид напитка: " + spiritLabel(subtype)
	}
	for _, fact := range v.required {
		group, _ := productfacts.Word(fact)
		if group == "style" && productHasTag(r.p, fact) {
			return "Стиль: " + vibeRULabel(fact)
		}
	}
	if v.beerStyle != "" && r.p.Kind == vibeBeer {
		if v.beerStyle == "dark" {
			return "Стиль: тёмное пиво"
		}

		return "Стиль: светлое пиво"
	}
	if v.context == vibeCinema && productHasTag(r.p, vibeEveningTag) {
		if productHasTag(r.p, "coffee") {
			return "Кофейный профиль для вечера"
		}

		return "Повод: вечер"
	}
	if v.context == vibeFriends && productHasTag(r.p, "friends") {
		return "Повод: встреча с друзьями"
	}
	if v.context == vibePicnicRU && productHasTag(r.p, "picnic") {
		return "Повод: пикник"
	}
	if len(v.kinds) > 0 && len(v.required) == 0 {
		return "Вид напитка: " + vibeRUKind(r.p.Kind)
	}
	for _, fact := range v.required {
		if !productHasTag(r.p, fact) {
			continue
		}
		if slices.Contains([]string{"white", "red", "rose"}, fact) {
			return "Цвет: " + vibeRULabel(fact)
		}

		return "Вкус: " + vibeRULabel(fact)
	}
	for _, hit := range r.hits {
		if productHasTag(r.p, hit) &&
			!slices.Contains(
				[]string{"evening", "party", "friends", "picnic", "dinner", "date"},
				hit,
			) {
			return "Признак: " + vibeRULabel(hit)
		}
	}
	for _, t := range occasions {
		if productHasTag(r.p, t) {
			return "Повод: " + vibeRUOccasion(t)
		}
	}

	return "Вид напитка: " + vibeRUKind(r.p.Kind)
}

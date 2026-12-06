package gateway

import (
	"slices"
	"strconv"
	"strings"
)

// vibeConstraints are structured filters parsed from free-form vibe text.
type vibeConstraints struct {
	MaxPrice int64 // minor units, 0 = none (parsed from "до N рублей")
	MaxAbv   int
	MinAbv   int      // basis points, 0 = none (parsed from "крепче N")
	Vintage  int      // year, 0 = none (parsed from a 4-digit year)
	Excluded []string // catalog tags to penalize (parsed from "не X")
}

// vibeExcludePenalty is subtracted per excluded tag on the product;
// vibeExcludeDescPenalty applies when the term only appears in the name or
// description (half weight, mirroring tag 0.2 vs desc 0.1 scoring).
const (
	vibeExcludePenalty     = 0.3
	vibeExcludeDescPenalty = 0.15
)

// vibePriceLeaders introduce a price cap.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibePriceLeaders = map[string]bool{
	"до": true, "бюджет": true, "бюджетом": true, "дешевле": true, "недорого": true,
}

// vibeCurrencyWords are consumed after a parsed price number.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeCurrencyWords = map[string]bool{
	"рубль": true, "рубля": true, "рублей": true, "руб": true, "р": true,
}

// vibeThousandWords multiply a parsed price number.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeThousandWords = map[string]bool{
	"тысяча": true, "тысячи": true, "тысяч": true, "тыс": true,
}

// vibeAbvUnits follow a parsed strength number.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeAbvUnits = map[string]bool{
	"градус": true, "градуса": true, "градусов": true,
	"процент": true, "процента": true, "процентов": true,
}

// vibeIntensifiers are transparent to negation ("не очень сладкое"
// negates сладкое, not очень).
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeIntensifiers = map[string]bool{
	"очень": true, "весьма": true, "совсем": true, "слишком": true, "прямо": true,
}

// vibeParseQuery splits free text into scoring words plus structured
// constraints. Constraint tokens (price numbers, years, strength numbers,
// negated words) are removed from the words so they never score directly.
func vibeParseQuery(text string) ([]string, vibeConstraints) {
	var vc vibeConstraints
	// Percent/degree suffixes die in the tokenizer, so scan the raw text.
	if bp := vibeScanAbvSymbols(text); bp > vc.MinAbv {
		vc.MinAbv = bp
	}
	toks := vibeSplit(text)
	consumed := make([]bool, len(toks))
	parseVibePrices(toks, consumed, &vc)
	parseVibeBareSums(toks, consumed, &vc)
	parseVibeAbv(toks, consumed, &vc)
	parseVibeVintage(toks, consumed, &vc)
	parseVibeNegations(toks, consumed, &vc)
	words := make([]string, 0, len(toks))
	for i, w := range toks {
		if !consumed[i] {
			words = append(words, w)
		}
	}

	return words, vc
}

// vibeScanAbvSymbols finds "45%" and "40°" in raw text (the tokenizer
// drops % and °) and returns the strongest basis-points value.
func vibeScanAbvSymbols(text string) int {
	best := 0
	rs := []rune(text)
	for i := 0; i < len(rs); {
		if rs[i] < '0' || rs[i] > '9' {
			i++

			continue
		}
		j := i
		for j < len(rs) && ((rs[j] >= '0' && rs[j] <= '9') || rs[j] == '.' || rs[j] == ',') {
			j++
		}
		k := j
		for k < len(rs) && rs[k] == ' ' {
			k++
		}
		if k < len(rs) && (rs[k] == '%' || rs[k] == '°') {
			f, ferr := strconv.ParseFloat(strings.Replace(string(rs[i:j]), ",", ".", 1), 64)
			if ferr == nil && f > 0 && f <= 100 {
				if bp := int(f*100 + 0.5); bp > best {
					best = bp
				}
			}
			i = k + 1

			continue
		}
		i = j
	}

	return best
}

// parseVibePrices consumes "до N [тыс] [руб]", "бюджет N", "дешевле N"
// and "не дороже N" into a minor-units price cap. The tightest cap wins.
func parseVibePrices(toks []string, consumed []bool, vc *vibeConstraints) {
	for i := range toks {
		if consumed[i] {
			continue
		}
		j := i
		if toks[i] == "не" && i+1 < len(toks) && toks[i+1] == "дороже" && !consumed[i+1] {
			j = i + 1
		} else if !vibePriceLeaders[toks[i]] {
			continue
		}
		num, next := parseVibeNumber(toks, consumed, j+1)
		if num <= 0 {
			continue
		}
		mult := int64(1)
		if next < len(toks) && !consumed[next] && vibeThousandWords[toks[next]] {
			mult = 1000
			consumed[next] = true
			next++
		}
		if next < len(toks) && !consumed[next] && vibeCurrencyWords[toks[next]] {
			consumed[next] = true
		}
		if rub := num * mult; rub > 0 && rub <= 100_000_000 {
			parsed := rub * 100
			if vc.MaxPrice == 0 || parsed < vc.MaxPrice {
				vc.MaxPrice = parsed
			}
			// Consume the whole span: leader, number, multiplier, currency.
			for k := i; k < next && k < len(toks); k++ {
				consumed[k] = true
			}
		}
	}
}

// parseVibeBareSums handles a sum without a leader ("вино 1000 рублей").
// A bare number with a currency word is always a price (never a vintage):
// the year rule only fires for standalone 4-digit numbers.
func parseVibeBareSums(toks []string, consumed []bool, vc *vibeConstraints) {
	for i := range toks {
		if consumed[i] {
			continue
		}
		num, next := parseVibeNumber(toks, consumed, i)
		if num <= 0 || next >= len(toks) || consumed[next] {
			continue
		}
		mult := int64(1)
		if vibeThousandWords[toks[next]] {
			mult = 1000
			consumed[next] = true
			next++
		}
		if next >= len(toks) || consumed[next] || !vibeCurrencyWords[toks[next]] {
			continue
		}
		consumed[next] = true
		if rub := num * mult; rub > 0 && rub <= 100_000_000 {
			parsed := rub * 100
			if vc.MaxPrice == 0 || parsed < vc.MaxPrice {
				vc.MaxPrice = parsed
			}
			for k := i; k <= next && k < len(toks); k++ {
				consumed[k] = true
			}
		}
	}
}

// parseVibeNumber joins consecutive digit tokens ("1 000" -> 1000) and
// reports the first unconsumed position after them.
func parseVibeNumber(toks []string, consumed []bool, from int) (int64, int) {
	var b strings.Builder
	j := from
	for j < len(toks) && !consumed[j] && isVibeDigits(toks[j]) {
		b.WriteString(toks[j])
		j++
	}
	if b.Len() == 0 {
		return 0, from
	}
	n, err := strconv.ParseInt(b.String(), 10, 64)
	if err != nil {
		return 0, from
	}

	return n, j
}

func isVibeDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}

	return true
}

// parseVibeAbv consumes strength markers: "крепче 40", "40 градусов",
// "45%", "40°". Descriptive words ("крепче") stay for scoring.
//
//nolint:goconst // Strength markers mirror request vocabulary.
func parseVibeAbv(toks []string, consumed []bool, vc *vibeConstraints) {
	for i := range toks {
		if consumed[i] {
			continue
		}
		if num, ok := vibeAbvSuffixNumber(toks[i]); ok {
			vc.MinAbv = max(vc.MinAbv, num)
			consumed[i] = true

			continue
		}
		if toks[i] == "крепче" {
			if num, next := parseVibeNumber(toks, consumed, i+1); num > 0 {
				if bp := num * 100; bp > 0 && bp <= 10000 {
					vc.MinAbv = max(vc.MinAbv, int(bp))
				}
				for k := i + 1; k < next; k++ {
					consumed[k] = true
				}
			}

			continue
		}
		if num, next := parseVibeNumber(toks, consumed, i); num > 0 &&
			next < len(toks) && !consumed[next] && vibeAbvUnits[toks[next]] {
			if bp := num * 100; bp > 0 && bp <= 10000 {
				vc.MinAbv = max(vc.MinAbv, int(bp))
			}
			for k := i; k <= next; k++ {
				consumed[k] = true
			}
		}
	}
}

// vibeAbvSuffixNumber parses "45%" and "40°" into basis points.
func vibeAbvSuffixNumber(tok string) (int, bool) {
	rest, ok := strings.CutSuffix(tok, "%")
	if !ok {
		rest, ok = strings.CutSuffix(tok, "°")
	}
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.Replace(rest, ",", ".", 1), 64)
	if err != nil || f <= 0 || f > 100 {
		return 0, false
	}

	return int(f*100 + 0.5), true
}

// parseVibeVintage consumes a 4-digit 1900-2100 year.
func parseVibeVintage(toks []string, consumed []bool, vc *vibeConstraints) {
	for i, w := range toks {
		if consumed[i] || len(w) != 4 || !isVibeDigits(w) {
			continue
		}
		y, err := strconv.Atoi(w)
		if err != nil || y < 1900 || y > 2100 || vc.Vintage != 0 {
			continue
		}
		vc.Vintage = y
		consumed[i] = true
	}
}

// vibeDislikeVerbs negate the following word on their own
// ("ненавижу ликер" excludes ликер).
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeDislikeVerbs = map[string]bool{
	"ненавижу": true, "ненавидишь": true, "ненавидит": true,
	"ненавидим": true, "ненавидите": true, "ненавидят": true,
	"ненавидеть": true,
}

// vibeLinkVerbs connect "не" to the real target ("не люблю ликер"
// negates ликер, not люблю).
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeLinkVerbs = map[string]bool{
	"люблю": true, "любишь": true, "любит": true, "любим": true,
	"любите": true, "любят": true, "любить": true,
	"нравится": true, "нравятся": true, "нравиться": true,
	"переношу": true, "переносишь": true, "переносит": true,
	"переносим": true, "переносите": true, "переносят": true,
	"переносить": true,
}

// parseVibeNegations consumes the target of "не X" / "без X" and records
// its catalog tags as excluded. Intensifiers are skipped ("не очень X").
//
//nolint:goconst // Negation particles mirror request vocabulary.
func parseVibeNegations(toks []string, consumed []bool, vc *vibeConstraints) {
	for i := range toks {
		if consumed[i] || (toks[i] != "не" && toks[i] != "без" && !vibeDislikeVerbs[toks[i]]) {
			continue
		}
		j := i + 1
		for j < len(toks) && (consumed[j] || vibeIsStop(toks[j]) || vibeIntensifiers[toks[j]]) {
			j++
		}
		if j >= len(toks) {
			continue
		}
		if vibeLinkVerbs[toks[j]] {
			consumed[j] = true
			j++
			for j < len(toks) && (consumed[j] || vibeIsStop(toks[j]) || vibeIntensifiers[toks[j]]) {
				j++
			}
			if j >= len(toks) {
				continue
			}
		}
		if vibeSpiritSubtype(toks[j]) != "" {
			consumed[j] = true

			continue
		}
		for _, t := range vibeExpandWords([]string{toks[j]}).tags {
			lt := strings.ToLower(t)
			if !slices.Contains(vc.Excluded, lt) {
				vc.Excluded = append(vc.Excluded, lt)
			}
		}
		consumed[j] = true
	}
}

// vibeEditDistance is the optimal-string-alignment Damerau-Levenshtein
// distance over runes: adjacent transposition costs 1.
func vibeEditDistance(a, b string) int {
	ar, br := []rune(a), []rune(b)
	n, m := len(ar), len(br)
	if n == 0 {
		return m
	}
	if m == 0 {
		return n
	}
	d := make([][]int, n+1)
	for i := range d {
		d[i] = make([]int, m+1)
		d[i][0] = i
	}
	for j := 1; j <= m; j++ {
		d[0][j] = j
	}
	for i := 1; i <= n; i++ {
		for j := 1; j <= m; j++ {
			cost := 0
			if ar[i-1] != br[j-1] {
				cost = 1
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ar[i-1] == br[j-2] && ar[i-2] == br[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}

	return d[n][m]
}

// vibeFuzzyEntries returns single-word dictionary indices within typo
// tolerance of the token. Short tokens never fuzzy-match: вино/пиво
// differ by one letter and must not conflate.
func vibeFuzzyEntries(token string) []int {
	n := 0
	for range token {
		n++
	}
	if n < 5 {
		return nil
	}
	maxD := 1
	if n >= 9 {
		maxD = 2
	}
	var out []int
	for ei, idx := range vibeDictIndex {
		if !idx.single {
			continue
		}
		if vibeEditDistance(token, idx.tokens[0]) <= maxD {
			out = append(out, ei)
		}
	}

	return out
}

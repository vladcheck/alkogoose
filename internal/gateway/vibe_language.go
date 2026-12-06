package gateway

import (
	"regexp"
	"slices"
	"strings"

	"github.com/vladcheck/alkogoose/internal/productfacts"
)

var vibeLanguageTokens = regexp.MustCompile(`[\pL\pN]+|[,;.!?…]`)

// parseVibeLanguage interprets exclusions and alternatives before ranking.
//
//nolint:gocognit,gocyclo,nestif,goconst,exhaustruct_v5,funlen,maintidx // Single-pass clause scanner; zero intents mark parse failures, terms mirror requests.
func parseVibeLanguage(text string) ([]string, vibeIntent, vibeConstraints, string) {
	text = strings.ReplaceAll(strings.ToLower(text), "ё", "е")
	if strings.Contains(text, "ингредиент") &&
		(strings.Contains(text, "без ") || strings.Contains(text, "не содержит")) {
		return nil, vibeIntent{}, vibeConstraints{}, "Состав ингредиентов не подтверждён в каталоге."
	}
	if i := strings.LastIndex(text, "хотя нет"); i >= 0 {
		text = text[i+len("хотя нет"):]
	}
	text = strings.ReplaceAll(text, "не только", "")
	text = strings.ReplaceAll(text, " но и ", " или ")
	text = vibeLanguageRecipient(text)
	tokens := vibeLanguageTokens.FindAllString(text, -1)
	var preference []string
	var scoped []string
	for i := 0; i < len(tokens); i++ {
		if tokens[i] == "не" && i+1 < len(tokens) && tokens[i+1] == "против" {
			i += 2
			for i < len(tokens) && !strings.ContainsAny(tokens[i], ",;.!?…") && tokens[i] != "но" && tokens[i] != "однако" {
				preference = append(preference, tokens[i])
				i++
			}
			if i < len(tokens) {
				scoped = append(scoped, tokens[i])
			}

			continue
		}
		scoped = append(scoped, tokens[i])
	}
	text = strings.Join(scoped, " ")
	if strings.Contains(text, " или ") {
		var branches []vibeIntent
		var words []string
		var combined vibeConstraints
		for part := range strings.SplitSeq(text, " или ") {
			w, b, vc, issue := parseVibeLanguage(part)
			if issue != "" {
				return nil, vibeIntent{}, vc, issue
			}
			words = append(words, w...)
			branches = append(branches, b)
			combined = vc
		}

		return append(words, preference...), vibeIntent{branches: branches}, combined, ""
	}
	tokens = vibeLanguageTokens.FindAllString(text, -1)
	var positive, negative []string
	neg := false
	hadTarget := false
	for i := 0; i < len(tokens); i++ {
		w := tokens[i]
		if strings.ContainsAny(w, ";.!?…") {
			neg = false

			continue
		}
		if w == "," {
			if i+1 >= len(tokens) ||
				(tokens[i+1] != "и" && tokens[i+1] != "ни" && !vibeLanguageIsKind(tokens[i+1])) {
				neg = false
			}

			continue
		}
		if w == "но" || w == "однако" {
			neg = false

			continue
		}
		if w == "без" || w == "кроме" || w == "ни" || vibeDislikeVerbs[w] {
			neg = true
			hadTarget = false

			continue
		}
		if w == "не" {
			if i+1 < len(tokens) && tokens[i+1] == "только" {
				i++

				continue
			}
			if i+1 < len(tokens) && (vibeLinkVerbs[tokens[i+1]] || tokens[i+1] == "могу") {
				i++
			}
			// A postposed verb negates the preceding noun.
			if i+1 == len(tokens) && len(positive) > 0 {
				for j, p := range slices.Backward(positive) {
					if vibeLanguageIsKind(p) {
						negative = append(negative, p)
						positive = append(positive[:j], positive[j+1:]...)

						break
					}
				}

				continue
			}
			neg = true
			hadTarget = false

			continue
		}
		if neg {
			if w == "и" || vibeIntensifiers[w] || vibeLinkVerbs[w] || w == "терпеть" {
				continue
			}
			if !vibeLanguageIsKind(w) {
				group, _ := productfacts.Word(w)
				if group == "" {
					corrected, ambiguous := vibeLanguageCorrection(w)
					if ambiguous {
						return nil, vibeIntent{}, vibeConstraints{}, "Уточните, какой напиток нужно исключить."
					}
					switch {
					case corrected != "":
						w = corrected
					case !hadTarget:
						return nil, vibeIntent{}, vibeConstraints{}, "Уточните, что нужно исключить."
					default:
						continue
					}
				}
			}
			negative = append(negative, w)
			hadTarget = true

			continue
		}
		positive = append(positive, w)
	}
	if neg && !hadTarget {
		return nil, vibeIntent{}, vibeConstraints{}, "Уточните, что нужно исключить."
	}
	posText := strings.Join(positive, " ")
	words, vc := vibeParseQuery(posText)
	intent := extractVibeIntent(posText, &vc)
	// A qualifier on an excluded drink excludes the qualifier, not the whole kind.
	if len(negative) > 0 {
		n := parseVibeTerms(negative)
		qualifiedKinds := make(map[string]bool)
		for _, w := range negative {
			group, value := productfacts.Word(w)
			for _, kind := range n.kinds {
				if group != "" && productfacts.Applicable(kind, group) {
					qualifiedKinds[kind] = true
				}
			}
			if group == "brightness" && slices.Contains(n.kinds, vibeBeer) {
				intent.excludedBeerStyle = value

				continue
			}
			if group != "" && group != "brightness" {
				intent.excluded = append(intent.excluded, value)
			}
		}
		for _, k := range n.kinds {
			if qualifiedKinds[k] {
				continue
			}
			if len(n.subtypes) > 0 &&
				slices.Contains(
					append([]string{vibeSpirits}, vibeSubtypeKinds[n.subtypes[0]]...),
					k,
				) {
				continue
			}
			if len(n.fortified) > 0 && k == vibeVermouth {
				continue
			}
			if !slices.Contains(intent.excludedKinds, k) {
				intent.excludedKinds = append(intent.excludedKinds, k)
			}
		}
		intent.excludedSubtypes = append(intent.excludedSubtypes, n.subtypes...)
		intent.excludedFortified = append(intent.excludedFortified, n.fortified...)
	}
	if strings.Contains(posText, "креплен") && len(intent.kinds) == 0 {
		intent.kinds = []string{vibeVermouth}
	}
	if intent.excludedBeerStyle != "" && strings.Contains(posText, "светл") {
		intent.kinds = []string{vibeBeer}
		intent.beerStyle = "light"
	}
	for _, k := range intent.kinds {
		if slices.Contains(intent.excludedKinds, k) {
			return nil, intent, vc, "Запрос содержит противоречивые требования к напитку."
		}
	}
	for _, s := range intent.subtypes {
		if slices.Contains(intent.excludedSubtypes, s) {
			return nil, intent, vc, "Запрос содержит противоречивые требования к напитку."
		}
	}

	return append(words, preference...), intent, vc, ""
}

// vibeLanguageRecipient resolves an omitted drink noun from the previous
// recipient's clause only when its qualifier applies to that catalog kind.
//
//nolint:gocognit,goconst,gosec // Clause rewrite with request terms; token is a word token, not a credential.
func vibeLanguageRecipient(text string) string {
	tokens := vibeLanguageTokens.FindAllString(text, -1)
	for i, token := range tokens {
		if token != "но" && token != "однако" {
			continue
		}
		after := tokens[i+1:]
		gift := false
		for j := 0; j+1 < len(after); j++ {
			if after[j] == "в" && after[j+1] == "подарок" {
				gift = true

				break
			}
		}
		if !gift {
			continue
		}
		if slices.ContainsFunc(after, vibeLanguageIsKind) {
			return strings.Join(after, " ")
		}
		var noun, kind string
		for _, word := range tokens[:i] {
			terms := parseVibeTerms([]string{word})
			for _, candidate := range terms.kinds {
				for _, qualifier := range after {
					group, _ := productfacts.Word(qualifier)
					if group == "" || !productfacts.Applicable(candidate, group) {
						continue
					}
					if kind != "" && kind != candidate {
						return strings.Join(after, " ")
					}
					noun, kind = word, candidate
				}
			}
		}
		if noun != "" {
			after = append(after, noun)
		}

		return strings.Join(after, " ")
	}

	return text
}

func vibeLanguageIsKind(word string) bool {
	v := parseVibeTerms([]string{word})

	return len(v.kinds) > 0 || len(v.subtypes) > 0 || len(v.fortified) > 0
}

//nolint:goconst // Catalog drink vocabulary for typo candidates.
func vibeLanguageCorrection(word string) (string, bool) {
	if len([]rune(word)) < 5 {
		return "", false
	}
	var matches []string
	for _, candidate := range []string{"ликер", "виски", "сидр", "водка", "коньяк", "текила", "вермут", "портвейн", "шампанское"} {
		if vibeEditDistance(word, candidate) == 1 {
			matches = append(matches, candidate)
		}
	}
	if len(matches) == 1 {
		return matches[0], false
	}

	return "", len(matches) > 1
}

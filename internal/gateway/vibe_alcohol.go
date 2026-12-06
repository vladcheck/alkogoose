package gateway

import (
	"regexp"
	"strings"

	"github.com/vladcheck/alkogoose/internal/store"
)

var (
	vibeAlcoholGeneric = regexp.MustCompile(
		`(?i)безалк[а-яё]*|неалкогол[а-яё]*|нул[её]вк[а-яё]*|б\s*/\s*а`,
	)
	vibeAlcoholStrict = regexp.MustCompile(
		`(?i)(?:совсем\s+)?без\s+алкогол[а-яё]*|ничего\s+с\s+алкогол[а-яё]*`,
	)
	vibeOptionalAlcohol   = regexp.MustCompile(`(?i)не\s+обязательно\s+безалк[а-яё]*`)
	vibeUnresolvedAlcohol = regexp.MustCompile(`(?i)алкогол[а-яё]*|этанол[а-яё]*`)
	vibeBareZero          = regexp.MustCompile(
		`(?:^|[[:space:][:punct:]])0(?:$|[[:space:][:punct:]])`,
	)
)

type vibeAlcoholPolicy struct{ generic, strict bool }

func parseVibeAlcohol(text string) (string, vibeAlcoholPolicy) {
	text = vibeOptionalAlcohol.ReplaceAllString(text, " ")
	policy := vibeAlcoholPolicy{
		strict:  vibeAlcoholStrict.MatchString(text),
		generic: vibeAlcoholGeneric.MatchString(text),
	}
	text = vibeAlcoholStrict.ReplaceAllString(text, " ")
	text = vibeAlcoholGeneric.ReplaceAllString(text, " ")

	return text, policy
}

func (p vibeAlcoholPolicy) matches(product store.Product) bool {
	if !p.strict && !p.generic {
		return true
	}
	_, high, known := product.StrengthInterval()
	if !known {
		return false
	}
	if p.strict {
		return high == 0
	}

	return product.NonAlcoholic && high <= 50
}

type vibeScopedBranch struct {
	bounds      vibeBounds
	intent      vibeIntent
	constraints vibeConstraints
	policy      vibeAlcoholPolicy
}

type vibeScopedQuery struct {
	global   vibeScopedBranch
	branches []vibeScopedBranch
}

//nolint:gocognit,gocyclo,funlen,exhaustruct_v5 // Scope splitter; zero branches mark unresolved scope.
func parseVibeScoped(text string) (string, vibeScopedQuery, string) {
	text = strings.ToLower(text)
	if i := strings.LastIndex(text, "хотя нет"); i >= 0 {
		text = text[i+len("хотя нет"):]
	}
	var result vibeScopedQuery
	global := ""
	if before, after, ok := strings.Cut(text, ":"); ok {
		global = before
		text = after
	}
	parts := strings.Split(text, " или ")
	if len(parts) > 1 {
		var globalSb75 strings.Builder
		for _, re := range []*regexp.Regexp{vibeAlcoholStrict, vibeAlcoholGeneric} {
			loc := re.FindStringIndex(parts[0])
			if loc == nil {
				continue
			}
			prefix := strings.Trim(
				strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(parts[0][:loc[0]]), "хочу")),
				", ",
			)
			if prefix == "" {
				globalSb75.WriteString(" " + parts[0][loc[0]:loc[1]])
				parts[0] = parts[0][:loc[0]] + parts[0][loc[1]:]
			}
		}
		global += globalSb75.String()
	}
	if len(parts) > 1 {
		if i := strings.LastIndex(parts[len(parts)-1], ","); i >= 0 {
			tail := strings.TrimSpace(parts[len(parts)-1][i+1:])
			if strings.HasPrefix(tail, "до ") || strings.HasPrefix(tail, "не дороже ") ||
				vibeAlcoholStrict.MatchString(tail) ||
				vibeAlcoholGeneric.MatchString(tail) {
				global += " " + tail
				parts[len(parts)-1] = parts[len(parts)-1][:i]
			}
		}
		last := strings.TrimSpace(parts[len(parts)-1])
		for _, re := range []*regexp.Regexp{vibeAlcoholStrict, vibeAlcoholGeneric} {
			loc := re.FindStringIndex(last)
			if loc != nil && loc[0] > 0 && strings.TrimSpace(last[loc[1]:]) == "" &&
				strings.TrimSpace(last[:loc[0]]) != "" {
				return "", result, "Уточните, к каким напиткам относится ограничение по алкоголю."
			}
		}
	}
	parse := func(raw string) (string, vibeScopedBranch, string) {
		clean, policy := parseVibeAlcohol(raw)
		clean, bounds := parseVibeBounds(clean)
		if vibeBareZero.MatchString(clean) {
			return "", vibeScopedBranch{}, "Уточните единицы измерения для нуля."
		}
		if vibeUnresolvedAlcohol.MatchString(clean) {
			return "", vibeScopedBranch{}, "Уточните ограничение по содержанию алкоголя."
		}
		words, intent, vc, issue := parseVibeLanguage(clean)
		_ = words
		if bounds.issue() != "" {
			issue = bounds.issue()
		}
		if policy.strict {
			bounds.add(0, false, true)
		}
		if policy.generic {
			bounds.add(50, false, true)
		}
		if bounds.issue() != "" {
			issue = bounds.issue()
		}

		return clean, vibeScopedBranch{
			bounds:      bounds,
			intent:      intent,
			constraints: vc,
			policy:      policy,
		}, issue
	}
	var issue string
	_, result.global, issue = parse(global)
	if issue != "" {
		return "", result, issue
	}
	cleanParts := make([]string, 0, len(parts))
	for _, part := range parts {
		clean, branch, err := parse(part)
		if err != "" {
			return "", result, err
		}
		combined := result.global.bounds
		if branch.bounds.minPrice.set {
			combined.add(branch.bounds.minPrice.value, true, false)
		}
		if branch.bounds.maxPrice.set {
			combined.add(branch.bounds.maxPrice.value, false, false)
		}
		if branch.bounds.minABV.set {
			combined.add(branch.bounds.minABV.value, true, true)
		}
		if branch.bounds.maxABV.set {
			combined.add(branch.bounds.maxABV.value, false, true)
		}
		if combined.issue() != "" {
			return "", result, combined.issue()
		}
		cleanParts = append(cleanParts, clean)
		result.branches = append(result.branches, branch)
	}

	return strings.Join(cleanParts, " или "), result, ""
}

func (b vibeScopedBranch) matches(p store.Product) bool {
	return b.bounds.matches(p) && b.policy.matches(p) &&
		b.intent.matchesNormalized(p, b.constraints)
}

func (q vibeScopedQuery) matches(p store.Product) bool {
	if !q.global.bounds.matches(p) || !q.global.policy.matches(p) ||
		!q.global.intent.matchesNormalized(p, q.global.constraints) {
		return false
	}
	for _, b := range q.branches {
		if b.matches(p) {
			return true
		}
	}

	return false
}

func (q vibeScopedQuery) strengthConstrained() bool {
	if q.global.policy.strict || q.global.policy.generic || q.global.bounds.minABV.set ||
		q.global.bounds.maxABV.set {
		return true
	}
	for _, b := range q.branches {
		if b.policy.strict || b.policy.generic || b.bounds.minABV.set || b.bounds.maxABV.set {
			return true
		}
	}

	return false
}

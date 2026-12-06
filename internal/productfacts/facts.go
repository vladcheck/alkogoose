package productfacts

import (
	"slices"
	"strings"
	"unicode"
)

// Word maps only explicit product attributes to their canonical values.
//
//nolint:goconst,gocyclo,funlen // Explicit vocabulary is kept together.
func Word(w string) (string, string) {
	w = strings.ToLower(strings.ReplaceAll(w, "ё", "е"))
	switch {
	case w == "dark" || strings.HasPrefix(w, "темн"):
		return "brightness", "dark"
	case w == "light" || w == "pale" || strings.HasPrefix(w, "светл"):
		return "brightness", "light"
	case w == "weissbier" || w == "hefeweizen":
		return "style", "weissbier"
	case w == "lager" || w == "pilsner" || w == "pils" || strings.HasPrefix(w, "лагер"):

		return "style", "lager"
	case w == "ale" || w == "эль" || w == "эля":
		return "style", "ale"
	case w == "stout" || strings.HasPrefix(w, "стаут"):
		return "style", "stout"
	case w == "porter" || strings.HasPrefix(w, "портер"):
		return "style", "porter"
	case w == "ipa":
		return "style", "ipa"
	case w == "coffee" || w == "кофе" || strings.HasPrefix(w, "кофейн"):
		return "liqueur_coffee", "coffee"
	case w == "cream" || strings.HasPrefix(w, "сливоч"):
		return "liqueur_cream", "cream"
	case w == "apple" || strings.HasPrefix(w, "яблоч"):
		return "fruit", "apple"
	case w == "pear" || strings.HasPrefix(w, "грушев"):
		return "fruit", "pear"
	case w == "cherry" || strings.HasPrefix(w, "вишн"):
		return "fruit", "cherry"
	case w == "red" || w == "rouge" || strings.HasPrefix(w, "красн"):
		return "color", "red"
	case w == "white" || w == "blanc" || strings.HasPrefix(w, "бел"):
		return "color", "white"
	case w == "rose" || w == "rosé" || strings.HasPrefix(w, "розов"):
		return "color", "rose"
	case w == "semi-dry":
		return "sweetness", "semi-dry"
	case w == "semi-sweet":
		return "sweetness", "semi-sweet"
	case w == "dry" || strings.HasPrefix(w, "сух"):
		return "sweetness", "dry"
	case w == "sweet" || strings.HasPrefix(w, "сладк"):
		return "sweetness", "sweet"
	case strings.HasPrefix(w, "полусух"):
		return "sweetness", "semi-dry"
	case strings.HasPrefix(w, "полусладк"):
		return "sweetness", "semi-sweet"
	case w == "brut" || strings.HasPrefix(w, "брют"):
		return "brut", "brut"
	}

	return "", ""
}

func factTokens(s string) []string {
	s = strings.ToLower(strings.ReplaceAll(s, "ё", "е"))
	s = strings.ReplaceAll(s, "semi-dry", "полусухое")
	s = strings.ReplaceAll(s, "semi-sweet", "полусладкое")
	s = strings.ReplaceAll(s, "demi-sec", "полусухое")

	return strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// Applicable reports whether a fact group describes this drink kind.
//
//nolint:goconst // Catalog kind vocabulary.
func Applicable(kind, group string) bool {
	switch group {
	case "style", "brightness":
		return kind == "beer"
	case "fruit":
		return kind == "cider"
	case "color":
		return kind == "wine" || kind == "champagne"
	case "sweetness":
		return kind == "wine" || kind == "champagne" || kind == "cider" ||
			kind == "vermouth" || kind == "sake" || kind == "mead"
	case "brut":
		return kind == "champagne"
	case "liqueur_coffee", "liqueur_cream":
		return kind == "liqueur"
	}

	return false
}

func collectFacts(kind string, words []string) map[string][]string {
	out := map[string][]string{}
	for _, word := range words {
		group, value := Word(word)
		if Applicable(kind, group) && !slices.Contains(out[group], value) {
			out[group] = append(out[group], value)
		}
	}

	return out
}

// Normalize resolves exact name evidence before tags. Ambiguous
// groups are omitted, so they cannot become claims in ranking or model input.
func Normalize(kind, name string, tags []string) []string {
	nameFacts := collectFacts(kind, factTokens(name))
	if kind == "beer" && len(nameFacts["brightness"]) == 0 &&
		(slices.Contains(nameFacts["style"], "stout") || slices.Contains(nameFacts["style"], "porter")) {
		nameFacts["brightness"] = []string{"dark"}
	}
	tagWords := make([]string, 0, len(tags))
	for _, tag := range tags {
		tagWords = append(tagWords, factTokens(tag)...)
	}
	tagFacts := collectFacts(kind, tagWords)
	chosen := map[string]string{}
	for _, group := range []string{"style", "brightness", "fruit", "color", "sweetness", "brut", "liqueur_coffee", "liqueur_cream"} {
		values := nameFacts[group]
		if len(values) == 0 {
			flavorNamed := len(nameFacts["liqueur_coffee"]) > 0 ||
				len(nameFacts["liqueur_cream"]) > 0
			if !flavorNamed || (group != "liqueur_coffee" && group != "liqueur_cream") {
				values = tagFacts[group]
			}
		}
		if group == "style" && slices.Contains(values, "ipa") && slices.Contains(values, "ale") &&
			len(values) == 2 {
			values = []string{"ipa"}
		}
		if len(values) == 1 {
			chosen[group] = values[0]
		}
	}
	clean := make([]string, 0, len(tags)+len(chosen))
	for _, tag := range tags {
		group, _ := Word(strings.ToLower(strings.ReplaceAll(tag, "ё", "е")))
		if Applicable(kind, group) {
			continue
		}
		// Multi-word sweetness tags must not leak conflicting facts.
		if f := collectFacts(kind, factTokens(tag)); len(f) > 0 {
			continue
		}
		clean = append(clean, tag)
	}
	for _, group := range []string{"style", "brightness", "fruit", "color", "sweetness", "brut", "liqueur_coffee", "liqueur_cream"} {
		if value := chosen[group]; value != "" && !slices.Contains(clean, value) {
			clean = append(clean, value)
		}
	}

	return clean
}

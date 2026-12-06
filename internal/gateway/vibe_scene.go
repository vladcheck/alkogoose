package gateway

import (
	"slices"
	"strings"
	"unicode"

	"github.com/vladcheck/alkogoose/internal/store"
)

// sceneEvidence uses only explicit catalog tags; broad settings such as an
// evening are weaker than a tag naming the requested occasion.
func sceneEvidence(text string, p store.Product) (int, string) {
	text = strings.ToLower(strings.ReplaceAll(text, "ё", "е"))
	has := func(terms ...string) bool {
		return slices.ContainsFunc(
			terms,
			func(term string) bool { return strings.Contains(text, term) },
		)
	}
	hasSushi, hasPasta, hasTomato := sceneFoodWords(text)
	switch {
	case has("барбекю", "шашлык", "bbq", "угл") && productHasTag(p, "bbq"):
		return 2, "Повод: барбекю"
	case has("настольн", "настол") && productHasTag(p, "friends"):
		return 2, "Повод: встреча с друзьями"
	case has("зим", "мороз") && productHasTag(p, "winter"):
		return 2, "Повод: зима"
	case hasSushi && productHasTag(p, "sushi"):
		return 2, "Сочетание: суши"
	case hasSushi && has("лосос", "рыб") && productHasTag(p, "fish"):
		return 2, "Сочетание: рыба"
	case hasPasta && hasTomato && productHasTag(p, "tomato-pasta"):
		return 2, "Сочетание: паста с томатным соусом"
	case has("паста", "томатн") && productHasTag(p, "pasta"):
		return 2, "Сочетание: паста"
	case has("кино", "фильм") && productHasTag(p, "cinema"):
		return 2, "Повод: кино дома"
	case has("кино", "фильм", "дожд", "ливн") && productHasTag(p, "evening"):
		if productHasTag(p, "coffee") {
			return 1, "Кофейный профиль для спокойного вечера"
		}

		return 1, "Повод: спокойный вечер"
	}

	return 0, ""
}

func sceneFoodWords(text string) (bool, bool, bool) {
	words := strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	sushi := slices.Contains(words, "суши") || slices.ContainsFunc(words, func(word string) bool {
		return strings.HasPrefix(word, "ролл")
	})
	pasta := slices.ContainsFunc(words, func(word string) bool {
		forms := []string{"паста", "пасты", "пасте", "пасту", "пастой", "пастою"}

		return slices.Contains(forms, word) ||
			strings.HasPrefix(word, "макарон") ||
			strings.HasPrefix(word, "спагетти")
	})
	tomato := false
	for i, word := range words {
		if (strings.HasPrefix(word, "томат") || strings.HasPrefix(word, "помидор")) &&
			(i == 0 || words[i-1] != "без") { //nolint:goconst // Local negation marker.
			tomato = true
		}
	}

	return sushi, pasta, tomato
}

func rankVibeScenes(ranked []recommendScored, text string) []recommendScored {
	for i := range ranked {
		ranked[i].scene, ranked[i].sceneReason = sceneEvidence(text, ranked[i].p)
	}
	slices.SortStableFunc(ranked, func(a, b recommendScored) int { return b.scene - a.scene })
	// Keep diversity within each evidence tier without moving a generic item
	// ahead of a product with a confirmed occasion.
	for start := 0; start < len(ranked); {
		end := start + 1
		for end < len(ranked) && ranked[end].scene == ranked[start].scene {
			end++
		}
		copy(ranked[start:end], vibeDiversify(ranked[start:end]))
		start = end
	}

	// A broad evening tag alone should not fill the whole list with variants
	// of one line when other available products can provide variety.
	if len(ranked) > 0 && ranked[0].scene == 1 {
		seen := map[string]int{}
		out := make([]recommendScored, 0, len(ranked))
		var deferred []recommendScored
		for _, r := range ranked {
			key := strings.ToLower(r.p.Brand) + "\x00" + strings.ToLower(r.p.Kind)
			if r.scene == 1 && seen[key] >= 2 {
				deferred = append(deferred, r)

				continue
			}
			seen[key]++
			out = append(out, r)
		}
		out = append(out, deferred...)

		return out
	}

	return ranked
}

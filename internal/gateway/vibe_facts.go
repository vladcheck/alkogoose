package gateway

import (
	"slices"
	"strings"

	"github.com/vladcheck/alkogoose/internal/productfacts"
	"github.com/vladcheck/alkogoose/internal/store"
)

func normalizeVibeProduct(p store.Product) store.Product {
	p.Tags = productfacts.Normalize(p.Kind, p.Name, p.Tags)

	return p
}

//nolint:goconst // Explicit vocabulary.
func parseFactTerms(toks []string, intent *vibeIntent) {
	context := len(intent.kinds) > 0
	for i, word := range toks {
		group, value := productfacts.Word(word)
		if group == "" || group == "brightness" {
			continue
		}
		neg := i > 0 && (toks[i-1] == "без" || toks[i-1] == "не")
		if group == "style" {
			if !neg && !slices.Contains(intent.kinds, vibeBeer) {
				intent.kinds = append(intent.kinds, vibeBeer)
			}
		} else if group != "brut" && (!context || !nearDrink(toks, i, group)) &&
			(group != "sweetness" || context || (len(toks) != 1 && !slices.Contains(toks, "хочется"))) {
			continue
		}
		if group == "brut" && !neg && !slices.Contains(intent.kinds, vibeChampagne) {
			intent.kinds = append(intent.kinds, vibeChampagne)
		}
		if neg {
			intent.excluded = append(intent.excluded, value)
		} else {
			intent.required = append(intent.required, value)
		}
	}
}

// nearDrink confines adjectives to a nearby relevant drink noun.
func nearDrink(words []string, pos int, group string) bool {
	for i := max(0, pos-2); i < min(len(words), pos+3); i++ {
		w := words[i]
		if (group == "liqueur_coffee" || group == "liqueur_cream") &&
			strings.HasPrefix(w, "ликер") {
			return true
		}
		if group == "fruit" && strings.HasPrefix(w, "сидр") {
			return true
		}
		if group == "color" &&
			(strings.HasPrefix(w, "вин") || strings.HasPrefix(w, "игрист") || strings.HasPrefix(w, "шампан")) {
			return true
		}
		if group == "sweetness" &&
			(strings.HasPrefix(w, "сидр") || strings.HasPrefix(w, "вин") || strings.HasPrefix(w, "игрист") || strings.HasPrefix(w, "шампан") ||
				strings.HasPrefix(w, "вермут") || strings.HasPrefix(w, "саке") || strings.HasPrefix(w, "медовух")) {
			return true
		}
	}

	return false
}

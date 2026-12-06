package gateway

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/vladcheck/alkogoose/internal/store"
)

type vibeLimit struct {
	value int64
	set   bool
}
type vibeBounds struct {
	minPrice, maxPrice, minABV, maxABV vibeLimit
	vintage                            int
	problem                            string
}

const (
	vbNum   = `[-+]?[0-9]+(?:[ \x{00a0}\x{202f}][0-9]{3})*(?:[.,][0-9]+)?`
	vbSpace = `[ \t\x{00a0}\x{202f}]*`
	vbMoney = `(?:тыс\.?` + vbSpace + `)?(?:₽|руб(?:лей|ля|ль|\.)?)`
)

var (
	vbRange = regexp.MustCompile(
		`(?i)(?:от` + vbSpace + `)?(` + vbNum + `)` + vbSpace + `(%|` + vbMoney + `)?` + vbSpace + `(?:до|[-–—])` + vbSpace + `(` + vbNum + `)` + vbSpace + `(%|` + vbMoney + `)`,
	)
	vbSingle = regexp.MustCompile(
		`(?i)(не` + vbSpace + `(?:дороже|крепче|более|больше|выше|меньше|менее)|дешевле|крепче|слабее|максимум|до|от|бюджет|за|только)?` + vbSpace + `(` + vbNum + `)` + vbSpace + `(%|` + vbMoney + `)?`,
	)
	vbVintage = regexp.MustCompile(`(?i)([0-9]{4})` + vbSpace + `(?:года|год(?:а|у)?|г\.)`)
)

//nolint:gocognit,gocyclo,nestif,goconst,funlen,maintidx // Single-pass numeric scanner; terms mirror request vocabulary.
func parseVibeBounds(text string) (string, vibeBounds) {
	var b vibeBounds
	removed := make([]bool, len(text))
	valid := func(start, end int) bool {
		if start > 0 {
			r, _ := utf8.DecodeLastRuneInString(text[:start])
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				return false
			}
		}
		if end < len(text) {
			r, _ := utf8.DecodeRuneInString(text[end:])
			if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '%' {
				return false
			}
		}
		for _, x := range removed[start:end] {
			if x {
				return false
			}
		}

		return true
	}
	mark := func(start, end int) {
		for i := start; i < end; i++ {
			removed[i] = true
		}
	}
	for _, m := range vbVintage.FindAllStringSubmatchIndex(text, -1) {
		if !valid(m[0], m[1]) {
			continue
		}
		n, _ := strconv.Atoi(text[m[2]:m[3]])
		if b.vintage != 0 && b.vintage != n {
			b.problem = "Указаны противоречивые годы урожая"
		}
		b.vintage = n
		mark(m[0], m[1])
	}
	for _, m := range vbRange.FindAllStringSubmatchIndex(text, -1) {
		if !valid(m[0], m[1]) {
			continue
		}
		part := func(i int) string {
			if m[i] < 0 {
				return ""
			}

			return text[m[i]:m[i+1]]
		}
		unit1, unit2 := part(4), part(8)
		abv := unit2 == "%"
		if unit1 != "" && (unit1 == "%") != abv {
			b.problem = "Указаны несовместимые единицы измерения"
			mark(m[0], m[1])

			continue
		}
		if unit1 == "" {
			unit1 = unit2
		}
		lo, ok1 := vibeNumber(part(2), unit1, abv)
		hi, ok2 := vibeNumber(part(6), unit2, abv)
		if !ok1 || !ok2 {
			b.problem = "Некорректное числовое ограничение"
		} else {
			b.add(lo, true, abv)
			b.add(hi, false, abv)
		}
		mark(m[0], m[1])
	}
	for _, m := range vbSingle.FindAllStringSubmatchIndex(text, -1) {
		start, end := m[4], m[5]
		if m[2] >= 0 {
			start = m[2]
		}
		if m[6] >= 0 {
			end = m[7]
		}
		if !valid(start, end) {
			continue
		}
		part := func(i int) string {
			if m[i] < 0 {
				return ""
			}

			return text[m[i]:m[i+1]]
		}
		op, num, unit := strings.Join(
			strings.Fields(strings.ToLower(part(2))),
			" ",
		), part(
			4,
		), part(
			6,
		)
		if unit == "" && op != "до" && op != "бюджет" {
			continue
		}
		// A unitless amount followed by a unit or year is not a price.
		if unit == "" {
			rest := strings.TrimSpace(text[end:])
			if strings.HasPrefix(rest, "%") || strings.HasPrefix(rest, "год") ||
				strings.HasPrefix(rest, "лет") ||
				strings.HasPrefix(rest, "мл") ||
				strings.HasPrefix(rest, "литр") ||
				strings.HasPrefix(rest, "л ") {
				continue
			}
		}
		abv := unit == "%"
		if (op == "крепче" || op == "не крепче" || op == "слабее" ||
			op == "не более" || op == "не больше" || op == "не выше" ||
			op == "не меньше" || op == "не менее" || op == "максимум") && !abv {
			continue
		}
		if (op == "дешевле" || op == "не дороже" || op == "бюджет" || op == "за") && abv {
			continue
		}
		n, ok := vibeNumber(num, unit, abv)
		if !ok {
			b.problem = "Некорректное числовое ограничение"
		} else {
			lower := op == "от" || op == "крепче" || op == "не меньше" || op == "не менее"
			if op == "дешевле" {
				n--
			}
			if op == "крепче" {
				n++
			}
			if n < 0 || abv && n > 10000 {
				b.problem = "Указаны противоречивые числовые ограничения"
			} else {
				b.add(n, lower, abv)
			}
		}
		mark(start, end)
	}
	var out strings.Builder
	for i := range len(text) {
		if !removed[i] {
			out.WriteByte(text[i])
		}
	}

	return out.String(), b
}

func vibeNumber(s, unit string, abv bool) (int64, bool) {
	s = strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "", ",", ".").Replace(s)
	f, err := strconv.ParseFloat(s, 64)
	scale := 100.0
	if strings.Contains(strings.ToLower(unit), "тыс") {
		scale *= 1000
	}
	n := f * scale
	if err != nil || math.IsInf(n, 0) || n < 0 || n > 1e12 || math.Abs(n-math.Round(n)) > 1e-7 ||
		(abv && n > 10000) {
		return 0, false
	}

	return int64(math.Round(n)), true
}

func (b *vibeBounds) add(n int64, lower, abv bool) {
	var p *vibeLimit
	switch {
	case abv && lower:
		p = &b.minABV
	case abv:
		p = &b.maxABV
	case lower:
		p = &b.minPrice
	default:
		p = &b.maxPrice
	}
	if !p.set || (lower && n > p.value) || (!lower && n < p.value) {
		*p = vibeLimit{n, true}
	}
	if (b.minPrice.set && b.maxPrice.set && b.minPrice.value > b.maxPrice.value) ||
		(b.minABV.set && b.maxABV.set && b.minABV.value > b.maxABV.value) {
		b.problem = "Указаны противоречивые числовые ограничения"
	}
}

func (b *vibeBounds) matches(p store.Product) bool {
	if b.problem != "" {
		return false
	}
	if b.vintage != 0 && p.VintageYear != b.vintage {
		return false
	}
	if b.minPrice.set && p.PriceMinor < b.minPrice.value ||
		b.maxPrice.set && p.PriceMinor > b.maxPrice.value {
		return false
	}
	if b.minABV.set || b.maxABV.set {
		low, high, known := p.StrengthInterval()
		if !known {
			return false
		}
		if b.minABV.set && int64(low) < b.minABV.value ||
			b.maxABV.set && int64(high) > b.maxABV.value {
			return false
		}
	}

	return true
}
func (b *vibeBounds) issue() string { return b.problem }
func (b *vibeBounds) summary() []string {
	var s []string
	if b.minPrice.set {
		s = append(s, fmt.Sprintf("цена от %.2f ₽", float64(b.minPrice.value)/100))
	}
	if b.maxPrice.set {
		s = append(s, fmt.Sprintf("цена до %.2f ₽", float64(b.maxPrice.value)/100))
	}
	if b.minABV.set {
		s = append(s, fmt.Sprintf("крепость от %.2f%%", float64(b.minABV.value)/100))
	}
	if b.maxABV.set {
		s = append(s, fmt.Sprintf("крепость до %.2f%%", float64(b.maxABV.value)/100))
	}
	if b.vintage != 0 {
		s = append(s, fmt.Sprintf("урожай %d года", b.vintage))
	}

	return s
}

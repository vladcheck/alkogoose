package store

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// kindSeed is the per-kind recipe used by SeedCatalog.
type kindSeed struct {
	kind     string
	prefix   string
	start    int // first SKU sequence number (avoids curated WINE-001/BEER-001/SPIRIT-001)
	volume   int
	abvMin   int
	abvMax   int
	priceMin int64
	priceMax int64
	vintage  bool // whether this kind carries a VintageYear
	brands   []string
	styles   []string
	editions []string
	descs    []string
	tags     [][]string
}

// seedTable drives all 200 catalog products: 40 wine, 40 beer,
// 50 spirits, 25 liqueur, 25 champagne, 20 cider.
var seedTable = []kindSeed{
	{
		kind:     "wine",
		prefix:   "WINE",
		start:    2,
		volume:   750,
		abvMin:   1100,
		abvMax:   1500,
		priceMin: 80000,
		priceMax: 500000,
		vintage:  true,
		brands: []string{
			"Torres",
			"Antinori",
			"Rioja Vega",
			"Fanagoria",
			"Massandra",
			"Trapiche",
			"Cloudy Bay",
			"Trimbach",
			"Marani",
			"Chablisienne",
		},
		styles: []string{
			"Chianti DOCG",
			"Rioja Reserva",
			"Bordeaux Rouge",
			"Malbec Mendoza",
			"Cabernet Sauvignon",
			"Pinot Noir",
			"Sangiovese di Toscana",
			"Mukuzani",
			"Chablis",
			"Riesling Trocken",
		},
		editions: []string{"Classico", "Riserva", "Gran Reserva", "Limited Edition"},
		descs: []string{
			"A refined %s with notes of ripe berries and a long finish.",
			"An elegant %s with balanced tannins and a silky palate.",
		},
		tags: [][]string{
			{"dry", "red", "dinner", "сухое", "красное", "ужин"},
			{"red", "reserve", "gift", "красное", "марочное", "подарок"},
			{"white", "dry", "fish", "белое", "сухое", "рыба"},
			{"red", "fruity", "party", "красное", "фруктовое", "вечеринка"},
			{"white", "crisp", "summer", "белое", "свежее", "лето"},
			{"red", "oak", "collector", "красное", "дубовое", "коллекция"},
		},
	},
	{
		kind:     "beer",
		prefix:   "BEER",
		start:    2,
		volume:   500,
		abvMin:   400,
		abvMax:   800,
		priceMin: 15000,
		priceMax: 60000,
		vintage:  false,
		brands: []string{
			"Baltika",
			"Zhiguli",
			"Klinskoe",
			"Kozel",
			"Pilsner Urquell",
			"Guinness",
			"Leffe",
			"Hoegaarden",
			"BrewDog",
			"Konix",
		},
		styles: []string{
			"Classic Lager",
			"IPA",
			"Stout",
			"Porter",
			"Weissbier",
			"Pilsner",
			"Pale Ale",
			"Brown Ale",
			"Wheat Ale",
			"Dark Lager",
		},
		editions: []string{"Original", "Premium", "Export", "Special"},
		descs: []string{
			"A crisp %s with a refreshing hop character.",
			"A smooth %s with rich malt and a clean finish.",
		},
		tags: [][]string{
			{"crisp", "lager", "party", "светлое", "лагер", "вечеринка"},
			{"hoppy", "ipa", "craft", "хмелевое", "ипа", "крафт"},
			{"dark", "malty", "winter", "темное", "солодовое", "зима"},
			{"light", "summer", "bbq", "легкое", "лето", "шашлык"},
			{"wheat", "soft", "friends", "пшеничное", "мягкое", "друзья"},
			{"craft", "bitter", "gift", "крафт", "горькое", "подарок"},
		},
	},
	{
		kind:     "spirits",
		prefix:   "SPIRIT",
		start:    2,
		volume:   700,
		abvMin:   3700,
		abvMax:   4500,
		priceMin: 250000,
		priceMax: 1500000,
		vintage:  false,
		brands: []string{
			"Macallan",
			"Glenfiddich",
			"Jameson",
			"Jack Daniel's",
			"Beluga",
			"Hennessy",
			"Remy Martin",
			"Bacardi",
			"Beefeater",
			"Olmeca",
		},
		styles: []string{
			"Single Malt Whisky",
			"Blended Whisky",
			"Bourbon",
			"Noble Vodka",
			"Cognac VSOP",
			"White Rum",
			"Dark Rum",
			"London Dry Gin",
			"Tequila Blanco",
			"Tequila Reposado",
		},
		editions: []string{"Classic", "Reserve", "12 YO", "Single Cask", "Limited Edition"},
		descs: []string{
			"A distinguished %s with deep oak and vanilla notes.",
			"A bold %s with a warm, lingering finish.",
		},
		tags: [][]string{
			{"oak", "gift", "premium", "дубовое", "подарок", "премиум"},
			{"strong", "neat", "collector", "крепкое", "чистый", "коллекция"},
			{"smooth", "cocktail", "party", "мягкое", "коктейль", "вечеринка"},
			{"aged", "reserve", "gift", "выдержанное", "марочное", "подарок"},
			{"intense", "sipping", "premium", "насыщенное", "дегустация", "премиум"},
			{"classic", "bar", "friends", "классика", "бар", "друзья"},
		},
	},
	{
		kind:     "liqueur",
		prefix:   "LIQ",
		start:    1,
		volume:   700,
		abvMin:   1500,
		abvMax:   3000,
		priceMin: 120000,
		priceMax: 600000,
		vintage:  false,
		brands:   []string{"Baileys", "Jagermeister", "Cointreau", "Bepi Tosolini", "Aperol"},
		styles: []string{
			"Cream Liqueur",
			"Herbal Liqueur",
			"Orange Liqueur",
			"Coffee Liqueur",
			"Cherry Liqueur",
		},
		editions: []string{"Original", "Cream", "Reserve", "Gold", "Black"},
		descs: []string{
			"A velvety %s with rich aroma, perfect over ice.",
			"A fragrant %s for cocktails and desserts.",
		},
		tags: [][]string{
			{"sweet", "dessert", "gift", "сладкое", "десерт", "подарок"},
			{"herbal", "digestif", "neat", "травяной", "дижестив", "чистый"},
			{"citrus", "cocktail", "party", "цитрус", "коктейль", "вечеринка"},
			{"cream", "coffee", "evening", "сливочное", "кофейное", "вечер"},
			{"fruity", "sweet", "friends", "фруктовое", "сладкое", "друзья"},
		},
	},
	{
		kind:     "champagne",
		prefix:   "CHAMP",
		start:    1,
		volume:   750,
		abvMin:   1100,
		abvMax:   1300,
		priceMin: 150000,
		priceMax: 900000,
		vintage:  true,
		brands: []string{
			"Moet & Chandon",
			"Veuve Clicquot",
			"Abrau-Durso",
			"Novy Svet",
			"Martini",
		},
		styles:   []string{"Brut", "Rose Brut", "Demi-Sec", "Prosecco DOC", "Asti Dolce"},
		editions: []string{"Imperial", "Prestige", "Celebration", "Grand Cuvee", "Rose Edition"},
		descs: []string{
			"A festive %s with fine bubbles and citrus notes.",
			"An elegant %s with delicate mousse and a fresh finish.",
		},
		tags: [][]string{
			{"brut", "celebration", "gift", "брют", "праздник", "подарок"},
			{"rose", "festive", "wedding", "розовое", "праздничное", "свадьба"},
			{"sparkling", "party", "toast", "игристое", "вечеринка", "тост"},
			{"sweet", "dessert", "holiday", "сладкое", "десерт", "праздник"},
			{"prosecco", "aperitif", "summer", "просекко", "аперитив", "лето"},
		},
	},
	{
		kind:     "cider",
		prefix:   "CIDER",
		start:    1,
		volume:   500,
		abvMin:   400,
		abvMax:   600,
		priceMin: 15000,
		priceMax: 40000,
		vintage:  false,
		brands:   []string{"Strongbow", "Somersby", "Stassen", "Bullevie", "Vasaras"},
		styles:   []string{"Apple Dry", "Apple Semi-Sweet", "Pear", "Cherry"},
		editions: []string{"Original", "Orchard", "Garden", "Harvest", "Summer"},
		descs: []string{
			"A refreshing %s with orchard-fruit aroma.",
			"A light %s with a crisp, juicy taste.",
		},
		tags: [][]string{
			{"apple", "light", "summer", "яблоко", "легкое", "лето"},
			{"pear", "sweet", "picnic", "груша", "сладкое", "пикник"},
			{"dry", "crisp", "bbq", "сухое", "свежее", "шашлык"},
			{"cherry", "fruity", "friends", "вишня", "фруктовое", "друзья"},
			{"low-alcohol", "refreshing", "party", "легкое", "освежающее", "вечеринка"},
		},
	},
}

// seedCounts fixes the per-kind product counts; must sum to 200.
var seedCounts = []int{40, 40, 50, 25, 25, 20}

// buildCatalog expands the seed tables into exactly 200 products.
func buildCatalog() []Product {
	var out []Product
	for ti, spec := range seedTable {
		n := seedCounts[ti]
		priceSpan := spec.priceMax - spec.priceMin
		abvSpan := spec.abvMax - spec.abvMin
		for i := range n {
			brand := spec.brands[i%len(spec.brands)]
			style := spec.styles[i%len(spec.styles)]
			edition := spec.editions[(i/len(spec.styles))%len(spec.editions)]
			name := strings.TrimSpace(fmt.Sprintf("%s %s %s", brand, style, edition))
			sku := fmt.Sprintf("%s-%03d", spec.prefix, spec.start+i)
			price := spec.priceMin + (int64(i)*7919)%(priceSpan+1)
			price -= price % 1000 // tidy to whole 10 RUB
			abv := spec.abvMin
			if abvSpan > 0 {
				abv += (i * 137) % (abvSpan + 1)
			}
			vintage := 0
			if spec.vintage {
				// Non-vintage sparkling styles stay 0.
				if spec.kind != "champagne" || (i%len(spec.styles)) < 3 {
					vintage = 2015 + (i*7)%9
				}
			}
			vol := spec.volume
			if spec.kind == "spirits" && i%5 == 4 {
				vol = 1000
			}
			out = append(out, Product{
				ID:          "",
				SKU:         sku,
				Name:        name,
				Description: fmt.Sprintf(spec.descs[i%len(spec.descs)], style),
				Kind:        spec.kind,
				Brand:       brand,
				AbvBp:       abv,
				VolumeMl:    vol,
				VintageYear: vintage,
				PriceMinor:  price,
				Currency:    defaultCurrency,
				Tags:        spec.tags[i%len(spec.tags)],
				PhotoURLs:   []string{fmt.Sprintf("/img/seed/%s.jpg", strings.ToLower(sku))},
				InStock:     i%25 != 24,
				CreatedAt:   time.Time{},
			})
		}
	}

	return out
}

// SeedCatalog seeds the mock catalog (200 products). It is idempotent:
// products whose SKU already exists are skipped. Returns the number of
// products newly added.
func (m *Memory) SeedCatalog() int {
	added := 0
	for _, p := range buildCatalog() {
		_, err := m.CreateProduct(p)
		if err == nil {
			added++
		} else if !errors.Is(err, ErrConflict) {
			// CreateProduct only fails on duplicate SKU; anything else
			// is unexpected, but never let one row stop the seed.
			continue
		}
	}

	return added
}

package store

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vladcheck/alkogoose/internal/productfacts"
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

// seedTable drives all 500 catalog products: 40 wine, 40 beer,
// 50 spirits, 25 liqueur, 25 champagne, 20 cider,
// plus 30 each of whiskey, vodka, cognac, rum, gin,
// tequila, vermouth, sake, mead and bitter.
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
			{"brut", "celebration", "gift", "holiday", "брют", "праздник", "подарок"},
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
	{
		kind:     "whiskey",
		prefix:   "WHIS",
		start:    1,
		volume:   700,
		abvMin:   4000,
		abvMax:   4600,
		priceMin: 300000,
		priceMax: 1800000,
		vintage:  false,
		brands: []string{
			"Macallan",
			"Glenfiddich",
			"Glenlivet",
			"Jameson",
			"Jack Daniel's",
			"Jim Beam",
			"Chivas Regal",
			"Ballantine's",
			"Auchentoshan",
			"Highland Park",
		},
		styles: []string{
			"Single Malt Scotch",
			"Blended Scotch",
			"Irish Whiskey",
			"Bourbon",
			"Rye Whiskey",
			"Tennessee Whiskey",
			"Speyside Malt",
			"Islay Malt",
		},
		editions: []string{"12 YO", "15 YO", "18 YO", "Single Cask", "Sherry Finish"},
		descs: []string{
			"A distinguished %s with peat smoke, honey and a long finish.",
			"A smooth %s with malt, dried fruit and gentle smoke.",
		},
		tags: [][]string{
			{"oak", "gift", "premium", "дубовое", "подарок", "премиум"},
			{"aged", "sipping", "collector", "выдержанное", "дегустация", "коллекция"},
			{"smooth", "neat", "bar", "мягкое", "чистый", "бар"},
			{"smoke", "peat", "neat", "дымное", "торфяное", "чистый"},
			{"reserve", "collector", "premium", "марочное", "коллекция", "премиум"},
			{"oak", "smooth", "sipping", "дубовое", "мягкое", "дегустация"},
		},
	},
	{
		kind:     "vodka",
		prefix:   "VOD",
		start:    1,
		volume:   500,
		abvMin:   3700,
		abvMax:   4000,
		priceMin: 80000,
		priceMax: 500000,
		vintage:  false,
		brands: []string{
			"Beluga",
			"Russian Standard",
			"Stolichnaya",
			"Grey Goose",
			"Finlandia",
			"Absolut",
			"Tsarskaya",
			"Baikal",
			"Green Mark",
			"Parliament",
		},
		styles: []string{
			"Classic Vodka",
			"Wheat Vodka",
			"Rye Vodka",
			"Premium Vodka",
			"Noble Vodka",
			"Honey Vodka",
			"Birch Vodka",
			"Grape Vodka",
		},
		editions: []string{"Original", "Premium", "Gold", "Platinum", "Export"},
		descs: []string{
			"A pure %s with a clean taste and a soft finish.",
			"A smooth %s, charcoal-filtered for extra softness.",
		},
		tags: [][]string{
			{"smooth", "neat", "bar", "мягкое", "чистый", "бар"},
			{"clean", "ice", "premium", "чистая", "лед", "премиум"},
			{"gift", "premium", "classic", "подарок", "премиум", "классика"},
			{"neat", "dinner", "classic", "чистый", "ужин", "классика"},
			{"cocktail", "bar", "smooth", "коктейль", "бар", "мягкое"},
			{"premium", "ice", "clean", "премиум", "лед", "чистая"},
		},
	},
	{
		kind:     "cognac",
		prefix:   "COG",
		start:    1,
		volume:   700,
		abvMin:   4000,
		abvMax:   4200,
		priceMin: 400000,
		priceMax: 2500000,
		vintage:  false,
		brands: []string{
			"Hennessy",
			"Remy Martin",
			"Martell",
			"Courvoisier",
			"Camus",
			"Frapin",
			"Delamain",
			"Ararat",
			"Kizlyar",
			"Hardy",
		},
		styles: []string{
			"Cognac VS",
			"Cognac VSOP",
			"Cognac XO",
			"Armenian Cognac",
			"Reserve Cognac",
			"Cognac Hors d'Age",
			"Borderies Cognac",
			"Grande Champagne Cognac",
		},
		editions: []string{"VS", "VSOP", "XO", "Reserve", "Hors d'Age"},
		descs: []string{
			"A noble %s with dried fruit and a silky, lingering finish.",
			"An elegant %s with walnut, honey and warm spice.",
		},
		// Single-prestige rows: stacking aged+premium+gift would outrank
		// the spirits-kind cognacs on the golden "дорогой коньяк" cases.
		tags: [][]string{
			{"aged", "sipping", "neat", "выдержанное", "дегустация", "чистый"},
			{"reserve", "sipping", "smooth", "марочное", "дегустация", "мягкое"},
			{"gift", "smooth", "neat", "подарок", "мягкое", "чистый"},
			{"premium", "sipping", "smooth", "премиум", "дегустация", "мягкое"},
			{"collector", "oak", "smooth", "коллекция", "дубовое", "мягкое"},
			{"gift", "oak", "neat", "подарок", "дубовое", "чистый"},
		},
	},
	{
		kind:     "rum",
		prefix:   "RUM",
		start:    1,
		volume:   700,
		abvMin:   3700,
		abvMax:   4500,
		priceMin: 250000,
		priceMax: 1200000,
		vintage:  false,
		brands: []string{
			"Bacardi",
			"Captain Morgan",
			"Havana Club",
			"Mount Gay",
			"Appleton",
			"Diplomatico",
			"Zacapa",
			"Kraken",
			"Malibu",
			"Planteray",
		},
		styles: []string{
			"White Rum",
			"Dark Rum",
			"Spiced Rum",
			"Coconut Rum",
			"Overproof Rum",
			"Agricole Rum",
			"Golden Rum",
			"Reserve Rum",
		},
		editions: []string{"Original", "Black", "Gold", "Anejo", "Reserva"},
		descs: []string{
			"A smooth %s with caramel, molasses and tropical fruit.",
			"A rich %s with brown sugar and a warm finish.",
		},
		tags: [][]string{
			{"cocktail", "bar", "aged", "коктейль", "бар", "выдержанное"},
			{"oak", "cocktail", "bar", "дубовое", "коктейль", "бар"},
			{"aged", "reserve", "tropical", "выдержанное", "марочное", "тропики"},
			{"cocktail", "molasses", "bar", "коктейль", "патока", "бар"},
			{"oak", "reserve", "premium", "дубовое", "марочное", "премиум"},
			{"tropical", "summer", "cocktail", "тропики", "лето", "коктейль"},
		},
	},
	{
		kind:     "gin",
		prefix:   "GIN",
		start:    1,
		volume:   700,
		abvMin:   3700,
		abvMax:   4500,
		priceMin: 200000,
		priceMax: 900000,
		vintage:  false,
		brands: []string{
			"Beefeater",
			"Gordon's",
			"Hendrick's",
			"Tanqueray",
			"Bombay Sapphire",
			"Barrister",
			"Plymouth",
			"Larios",
			"Seagram's",
			"Whitley Neill",
		},
		styles: []string{
			"London Dry Gin",
			"Distilled Gin",
			"Pink Gin",
			"Sloe Gin",
			"Old Tom Gin",
			"Navy Strength Gin",
			"Citrus Gin",
			"Herbal Gin",
		},
		editions: []string{"Classic", "Dry", "Pink", "Reserve", "Export"},
		descs: []string{
			"A crisp %s with juniper, citrus and fresh herbs.",
			"A fragrant %s for tonic pairings and cocktails.",
		},
		tags: [][]string{
			{"cocktail", "bar", "citrus", "коктейль", "бар", "цитрус"},
			{"herbal", "cocktail", "aperitif", "травяной", "коктейль", "аперитив"},
			{"citrus", "summer", "bar", "цитрус", "лето", "бар"},
			{"neat", "smooth", "bar", "чистый", "мягкое", "бар"},
			{"cocktail", "citrus", "neat", "коктейль", "цитрус", "чистый"},
			{"herbal", "summer", "aperitif", "травяной", "лето", "аперитив"},
		},
	},
	{
		kind:     "tequila",
		prefix:   "TEQ",
		start:    1,
		volume:   700,
		abvMin:   3500,
		abvMax:   4000,
		priceMin: 250000,
		priceMax: 1200000,
		vintage:  false,
		brands: []string{
			"Olmeca",
			"Jose Cuervo",
			"Sauza",
			"Patron",
			"Don Julio",
			"Espolon",
			"Cazadores",
			"Herradura",
			"El Jimador",
			"Corralejo",
		},
		styles: []string{
			"Tequila Blanco",
			"Tequila Reposado",
			"Tequila Anejo",
			"Tequila Extra Anejo",
			"Mezcal Joven",
			"Mezcal Reposado",
			"Cristalino",
			"Gold Tequila",
		},
		editions: []string{"Blanco", "Reposado", "Anejo", "Cristalino", "Reserva"},
		descs: []string{
			"A bright %s with agave, lime and black pepper.",
			"A smooth %s with roasted agave and a clean finish.",
		},
		tags: [][]string{
			{"cocktail", "bar", "lime", "коктейль", "бар", "лайм"},
			{"shot", "salt", "lime", "шот", "соль", "лайм"},
			{"cocktail", "neat", "bar", "коктейль", "чистый", "бар"},
			{"premium", "sipping", "smooth", "премиум", "дегустация", "мягкое"},
			{"agave", "cocktail", "bar", "агава", "коктейль", "бар"},
			{"neat", "citrus", "smooth", "чистый", "цитрус", "мягкое"},
		},
	},
	{
		kind:     "vermouth",
		prefix:   "VER",
		start:    1,
		volume:   1000,
		abvMin:   1400,
		abvMax:   1800,
		priceMin: 100000,
		priceMax: 450000,
		vintage:  false,
		brands: []string{
			"Martini",
			"Cinzano",
			"Noilly Prat",
			"Dolin",
			"Carpano",
			"Gancia",
			"Delasy",
			"Massandra",
			"Fanagoria",
			"Lustau",
		},
		styles: []string{
			"Rosso Vermouth",
			"Bianco Vermouth",
			"Dry Vermouth",
			"Rose Vermouth",
			"Ruby Port",
			"Tawny Port",
			"Fino Sherry",
			"Oloroso Sherry",
		},
		editions: []string{"Rosso", "Bianco", "Classico", "Riserva", "Secco"},
		descs: []string{
			"An aromatic %s with herbs, flowers and citrus peel.",
			"A balanced %s for aperitivo hour and cocktails.",
		},
		tags: [][]string{
			{"dry", "aperitif", "cocktail", "сухое", "аперитив", "коктейль"},
			{"sweet", "dessert", "aperitif", "сладкое", "десерт", "аперитив"},
			{"herbal", "bitter", "aperitif", "травяной", "горькое", "аперитив"},
			{"citrus", "cocktail", "bar", "цитрус", "коктейль", "бар"},
			{"dry", "herbal", "bar", "сухое", "травяной", "бар"},
			{"sweet", "aperitif", "summer", "сладкое", "аперитив", "лето"},
		},
	},
	{
		kind:     "sake",
		prefix:   "SAKE",
		start:    1,
		volume:   720,
		abvMin:   1400,
		abvMax:   1600,
		priceMin: 150000,
		priceMax: 700000,
		vintage:  false,
		brands: []string{
			"Gekkeikan",
			"Dassai",
			"Hakkaisan",
			"Kubota",
			"Ozeki",
			"Hakutsuru",
			"Dewazakura",
			"Kokuryu",
			"Born",
			"Kurosawa",
		},
		styles: []string{
			"Junmai Daiginjo",
			"Junmai Ginjo",
			"Honjozo",
			"Junmai",
			"Nigori",
			"Sparkling Sake",
			"Namazake",
			"Koshu",
		},
		editions: []string{"Premium", "Reserve", "Draft", "Aged", "Festival"},
		descs: []string{
			"A delicate %s with melon, flowers and a clean finish.",
			"A smooth %s with rice, pear and soft acidity.",
		},
		tags: [][]string{
			{"smooth", "sushi", "dinner", "мягкое", "суши", "ужин"},
			{"dry", "fish", "sushi", "сухое", "рыба", "суши"},
			{"sweet", "fruity", "dessert", "сладкое", "фруктовое", "десерт"},
			{"premium", "gift", "sipping", "премиум", "подарок", "дегустация"},
			{"clean", "neat", "bar", "чистое", "чистый", "бар"},
			{"dry", "smooth", "sushi", "сухое", "мягкое", "суши"},
		},
	},
	{
		kind:     "mead",
		prefix:   "MEAD",
		start:    1,
		volume:   500,
		abvMin:   500,
		abvMax:   800,
		priceMin: 20000,
		priceMax: 80000,
		vintage:  false,
		brands: []string{
			"Suzdalsky",
			"Medovy Spas",
			"Kolomensky",
			"Starorussky",
			"Medovarus",
			"Veles",
			"Dobry Med",
			"Pchelnik",
			"Lukomorye",
			"Yaroslavsky",
		},
		styles: []string{
			"Classic Mead",
			"Berry Mead",
			"Linden Mead",
			"Buckwheat Mead",
			"Cherry Mead",
			"Spiced Mead",
			"Apple Mead",
			"Hoppy Mead",
		},
		editions: []string{"Original", "Honey", "Berry", "Spiced", "Reserve"},
		descs: []string{
			"A mellow %s with honey, flowers and soft spice.",
			"A smooth %s with buckwheat honey and a gentle finish.",
		},
		// Every row carries sweet so "не сладкое" exclusion filters mead out.
		tags: [][]string{
			{"honey", "sweet", "summer", "мед", "сладкое", "лето"},
			{"honey", "sweet", "light", "мед", "сладкое", "легкое"},
			{"sweet", "fruity", "picnic", "сладкое", "фруктовое", "пикник"},
			{"honey", "sweet", "dessert", "мед", "сладкое", "десерт"},
			{"sweet", "light", "refreshing", "сладкое", "легкое", "освежающее"},
			{"honey", "sweet", "smooth", "мед", "сладкое", "мягкое"},
		},
	},
	{
		kind:     "bitter",
		prefix:   "BIT",
		start:    1,
		volume:   500,
		abvMin:   2000,
		abvMax:   4500,
		priceMin: 150000,
		priceMax: 800000,
		vintage:  false,
		brands: []string{
			"Fernet-Branca",
			"Campari",
			"Becherovka",
			"Riga Balsam",
			"Unicum",
			"Angostura",
			"Cynar",
			"Bitter Truth",
			"Suze",
			"Gammel Dansk",
		},
		styles: []string{
			"Herbal Bitter",
			"Aperitivo Bitter",
			"Black Balsam",
			"Fernet",
			"Amaro",
			"Orange Bitter",
			"Gentian Bitter",
			"Aromatic Bitter",
		},
		editions: []string{"Original", "Black", "Rosso", "Reserve", "Export"},
		descs: []string{
			"A bold %s with bitter herbs, roots and spice.",
			"An intense %s with gentian, citrus peel and a dry finish.",
		},
		tags: [][]string{
			{"bitter", "herbal", "digestif", "горькое", "травяной", "дижестив"},
			{"cocktail", "bar", "aperitif", "коктейль", "бар", "аперитив"},
			{"bitter", "neat", "digestif", "горькое", "чистый", "дижестив"},
			{"herbal", "aperitif", "bar", "травяной", "аперитив", "бар"},
			{"bitter", "cocktail", "neat", "горькое", "коктейль", "чистый"},
			{"digestif", "herbal", "bar", "дижестив", "травяной", "бар"},
		},
	},
}

// seedCounts fixes the per-kind product counts; must sum to 500.
var seedCounts = []int{40, 40, 50, 25, 25, 20, 30, 30, 30, 30, 30, 30, 30, 30, 30, 30}

// oldKindStyleTags binds the legacy mixed-shelf kinds' styles to compatible
// tag rows. Styles and tags used to cycle independently (style=i%N, tags=i%M),
// stamping e.g. white tags on Chianti or dark tags on Wheat Ale. Every style
// maps to a row whose color/brightness/fruit facts agree with the style name;
// the tag vocabulary itself is unchanged. The dedicated new kinds already
// carry aligned rows, so they are not listed here.
var oldKindStyleTags = map[string][]int{
	// Chianti, Rioja, Bordeaux, Malbec, Cabernet, Pinot, Sangiovese,
	// Mukuzani are red; Chablis and Riesling Trocken are white.
	"wine": {0, 1, 3, 5, 0, 1, 3, 5, 2, 4},
	// Lager, IPA, Stout, Porter, Weissbier, Pilsner, Pale Ale, Brown Ale,
	// Wheat Ale, Dark Lager: dark maps to the dark row, wheat to wheat.
	"beer": {0, 1, 2, 2, 4, 3, 5, 5, 4, 2},
	// Brut, Rose, Demi-Sec, Prosecco, Asti: Demi-Sec keeps the sparkling
	// row (no sweetness claim, so no contradiction), Asti takes sweet.
	"champagne": {0, 1, 2, 4, 3},
}

// oldKindStyleBrands pairs legacy mixed-shelf brands with plausible styles.
// The spirits shelf mixes whisky/vodka/cognac/rum/gin/tequila houses, so the
// shared i%N cycle stamped e.g. Beluga on Cognac VSOP or Beefeater on Tequila
// Blanco. Each entry lists plausible brands per style index; the shelf cycle
// number picks among them.
var oldKindStyleBrands = map[string][][]string{
	"spirits": {
		{"Macallan", "Glenfiddich"},
		{"Jameson"},
		{"Jack Daniel's"},
		{"Beluga"},
		{"Hennessy", "Remy Martin"},
		{"Bacardi"},
		{"Bacardi"},
		{"Beefeater"},
		{"Olmeca"},
		{"Olmeca"},
	},
	"liqueur": {
		{"Baileys"},
		{"Jagermeister"},
		{"Cointreau", "Aperol"},
		{"Baileys"},
		{"Bepi Tosolini"},
	},
	"champagne": {
		{"Moet & Chandon"},
		{"Veuve Clicquot"},
		{"Abrau-Durso", "Novy Svet"},
		{"Martini"},
		{"Martini"},
	},
}

// These pairings and occasions describe the synthetic cards, not the real
// producers whose names are used by the demo generator.
var curatedSceneTags = map[string][]string{
	"WINE-010":  {"sushi"},        // Chablis
	"WINE-011":  {"sushi"},        // dry Riesling
	"CHAMP-001": {"sushi"},        // brut sparkling wine
	"WINE-002":  {"tomato-pasta"}, // Chianti
	"WINE-012":  {"tomato-pasta"}, // Chianti
	"WINE-008":  {"tomato-pasta"}, // Sangiovese
	"BEER-002":  {"cinema"},
	"CIDER-001": {"cinema"},
	"LIQ-004":   {"cinema"},
}

// buildCatalog expands the seed tables into exactly 500 products.
func buildCatalog() []Product {
	var out []Product
	for ti, spec := range seedTable {
		n := seedCounts[ti]
		priceSpan := spec.priceMax - spec.priceMin
		abvSpan := spec.abvMax - spec.abvMin
		for i := range n {
			styleIdx := i % len(spec.styles)
			brand := spec.brands[i%len(spec.brands)]
			if pools, ok := oldKindStyleBrands[spec.kind]; ok {
				pool := pools[styleIdx]
				brand = pool[(i/len(spec.styles))%len(pool)]
			}
			style := spec.styles[styleIdx]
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
				if spec.kind != "champagne" || styleIdx < 3 {
					vintage = 2015 + (i*7)%9
				}
			}
			vol := spec.volume
			if spec.kind == "spirits" && i%5 == 4 {
				vol = 1000
			}
			tags := seedTagsFor(spec, i, styleIdx, sku)
			tags = append(tags, curatedSceneTags[sku]...)
			out = append(out, Product{
				ID:           "",
				SKU:          sku,
				Name:         name,
				Description:  fmt.Sprintf(spec.descs[i%len(spec.descs)], style),
				Kind:         spec.kind,
				Brand:        brand,
				AbvBp:        abv,
				AbvMode:      AbvModeExact,
				VolumeMl:     vol,
				VintageYear:  vintage,
				PriceMinor:   price,
				NonAlcoholic: false,
				Currency:     defaultCurrency,
				Tags:         productfacts.Normalize(spec.kind, name, tags),
				PhotoURLs:    []string{seedPhotoURL(spec.kind, sku, spec.start+i)},
				InStock:      i%25 != 24,
				CreatedAt:    time.Time{},
			})
		}
	}

	return out
}

// seedPhotoPool maps a catalog kind without its own on-disk pool to an
// existing pool under web/public/img/seed/<prefix>-NNN.jpg. Pools are
// 1-based; beer, spirit and wine start at 002 (001 was never shipped).
// Kinds with a dedicated pool keep the SKU-derived filename.
var seedPhotoPool = map[string]struct {
	prefix string
	base   int
	size   int
	salt   int
}{
	"whiskey":  {"spirit", 2, 50, 0},
	"vodka":    {"spirit", 2, 50, 7},
	"cognac":   {"spirit", 2, 50, 14},
	"rum":      {"spirit", 2, 50, 21},
	"gin":      {"spirit", 2, 50, 28},
	"tequila":  {"spirit", 2, 50, 35},
	"vermouth": {"wine", 2, 40, 5},
	"sake":     {"wine", 2, 40, 18},
	"mead":     {"beer", 2, 40, 9},
	"bitter":   {"liq", 1, 25, 3},
}

func seedPhotoURL(kind, sku string, seq int) string {
	pool, ok := seedPhotoPool[kind]
	if !ok {
		return fmt.Sprintf("/img/seed/%s.jpg", strings.ToLower(sku))
	}
	n := pool.base + (pool.salt+seq)%pool.size

	return fmt.Sprintf("/img/seed/%s-%03d.jpg", pool.prefix, n)
}

// seedTagsFor picks the tag row for one card: legacy mixed-shelf kinds use
// the style-bound row, new kinds keep the positional cycle. The WINE-011/012
// overrides only top up cards that still miss dry after binding.
func seedTagsFor(spec kindSeed, i, styleIdx int, sku string) []string {
	tags := slices.Clone(spec.tags[i%len(spec.tags)])
	if rows, ok := oldKindStyleTags[spec.kind]; ok {
		tags = slices.Clone(spec.tags[rows[styleIdx]])
	}
	if sku == "WINE-011" && !slices.Contains(tags, "dry") {
		tags = slices.DeleteFunc(tags, func(tag string) bool {
			return tag == "red" || tag == "красное"
		})
		tags = append(tags, "white", "dry")
	}
	if sku == "WINE-012" && !slices.Contains(tags, "dry") {
		tags = slices.DeleteFunc(tags, func(tag string) bool {
			return tag == "white" || tag == "белое"
		})
		tags = append(tags, "red", "dry")
	}

	return tags
}

// SeedCatalog seeds the mock catalog (500 products). It is idempotent:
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

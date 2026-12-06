package gateway

import (
	"strings"
	"unicode"
)

// Vibe phase 1: rule-based RU/EN dictionary.
//
// A vibe query is normalized (lowercase, e->е, split on punctuation),
// matched against dictionary phrases and tokens, and expanded into
// catalog tags, product kinds and occasion tags. Matches on product
// tags weigh more than matches on name/description, which in turn
// weigh more than kind matches. No external dependencies.

// vibeDictEntry maps one canonical phrase to catalog vocabulary.
// Tags use the English catalog tag namespace so they hit product tags
// directly; kinds are product kinds; occasions reuse catalog tags that
// denote serving occasions.
type vibeDictEntry struct {
	phrase    string
	tags      []string
	kinds     []string
	occasions []string
}

// vibeDictEntries is the extensible RU/EN phrase table. Add new rows to
// cover more queries; keep tags inside the catalog tag namespace so
// they score as tag hits.
//
//nolint:goconst,exhaustruct_v5,gochecknoglobals // Data table: sparse rows and repeated tag strings are intentional.
var vibeDictEntries = []vibeDictEntry{
	// Taste and body, RU.
	{phrase: "сухое", tags: []string{"dry"}},
	{phrase: "полусухое", tags: []string{"dry"}},
	{phrase: "сухое белое", tags: []string{"dry", "white"}},
	{phrase: "красное сухое", tags: []string{"red", "dry"}},
	{phrase: "терпкое", tags: []string{"red", "dinner"}},
	{phrase: "танинное", tags: []string{"red", "dinner"}},
	{phrase: "сладкое", tags: []string{"sweet", "dessert"}},
	{phrase: "полусладкое", tags: []string{"sweet"}},
	{phrase: "сладкий десерт", tags: []string{"sweet", "dessert"}},
	{phrase: "десертное", tags: []string{"sweet", "dessert"}},
	{phrase: "брют", tags: []string{"brut"}, occasions: []string{"celebration"}},
	{phrase: "кислое", tags: []string{"crisp"}},
	{phrase: "горькое", tags: []string{"bitter"}},
	{phrase: "мягкое", tags: []string{"smooth", "soft"}},
	{phrase: "нежное", tags: []string{"soft", "smooth"}},
	{phrase: "освежающее", tags: []string{"refreshing", "crisp", "light"}},
	{phrase: "легкое", tags: []string{"light", "crisp"}},
	{phrase: "крепкое", tags: []string{"strong"}},
	{phrase: "крепче", tags: []string{"strong"}},
	{phrase: "покрепче", tags: []string{"strong"}},
	{phrase: "легче", tags: []string{"light"}},
	{phrase: "слаще", tags: []string{"sweet"}},
	{phrase: "суше", tags: []string{"dry"}},
	{phrase: "мягче", tags: []string{"smooth", "soft"}},
	{phrase: "фруктовое", tags: []string{"fruity"}},
	{phrase: "цитрусовое", tags: []string{"citrus"}},
	{phrase: "цитрус", tags: []string{"citrus"}},
	{phrase: "травяное", tags: []string{"herbal"}},
	{phrase: "пряное", tags: []string{"herbal", "digestif"}},
	{phrase: "сливочное", tags: []string{"cream"}},
	{phrase: "кофейное", tags: []string{"coffee"}},
	{phrase: "шоколадное", tags: []string{"dessert", "sweet"}},
	{phrase: "ванильное", tags: []string{"oak", "smooth"}},
	{phrase: "медовое", tags: []string{"sweet", "smooth"}},
	{phrase: "дубовое", tags: []string{"oak"}},
	{phrase: "выдержанное", tags: []string{"aged", "oak", "reserve"}},
	{phrase: "хмелевое", tags: []string{"hoppy"}},
	{phrase: "солодовое", tags: []string{"malty"}},

	// Drink types, RU.
	{phrase: "красное", tags: []string{"red"}},
	{phrase: "белое", tags: []string{"white"}},
	{phrase: "розовое", tags: []string{"rose"}},
	{phrase: "игристое", tags: []string{"sparkling"}, occasions: []string{"celebration"}},
	{
		phrase:    "шампанское",
		tags:      []string{"sparkling"},
		kinds:     []string{"champagne"},
		occasions: []string{"celebration"},
	},
	{
		phrase: "розовое шампанское",
		tags:   []string{"rose", "sparkling"},
		kinds:  []string{"champagne"},
	},
	{phrase: "вино", kinds: []string{"wine"}},
	{phrase: "красное вино", tags: []string{"red"}, kinds: []string{"wine"}},
	{phrase: "белое вино", tags: []string{"white"}, kinds: []string{"wine"}},
	{phrase: "пиво", kinds: []string{"beer"}},
	{phrase: "лагер", tags: []string{"lager"}, kinds: []string{"beer"}},
	{phrase: "светлое пиво", tags: []string{"light", "lager"}, kinds: []string{"beer"}},
	{phrase: "светлое", tags: []string{"light"}},
	{phrase: "темное пиво", tags: []string{"dark", "malty"}, kinds: []string{"beer"}},
	{phrase: "темное", tags: []string{"dark"}},
	{phrase: "ипа", tags: []string{"ipa", "hoppy", "craft"}, kinds: []string{"beer"}},
	{phrase: "стаут", tags: []string{"dark", "malty"}, kinds: []string{"beer"}},
	{phrase: "портер", tags: []string{"dark"}, kinds: []string{"beer"}},
	{phrase: "пшеничное", tags: []string{"wheat", "soft"}, kinds: []string{"beer"}},
	{phrase: "эль", tags: []string{"craft"}, kinds: []string{"beer"}},
	{phrase: "крафтовое", tags: []string{"craft"}},
	{phrase: "виски", tags: []string{"oak"}, kinds: []string{"spirits"}},
	{phrase: "односолодовый", tags: []string{"aged", "reserve"}, kinds: []string{"spirits"}},
	{phrase: "бурбон", tags: []string{"oak", "sweet"}, kinds: []string{"spirits"}},
	{phrase: "водка", kinds: []string{"spirits"}},
	{phrase: "коньяк", tags: []string{"aged", "premium"}, kinds: []string{"spirits"}},
	{phrase: "ром", tags: []string{"cocktail"}, kinds: []string{"spirits"}},
	{phrase: "джин", tags: []string{"herbal", "cocktail"}, kinds: []string{"spirits"}},
	{phrase: "текила", tags: []string{"party"}, kinds: []string{"spirits"}},
	{phrase: "ликер", tags: []string{"sweet", "dessert"}, kinds: []string{"liqueur"}},
	{phrase: "сливочный ликер", tags: []string{"cream", "sweet"}, kinds: []string{"liqueur"}},
	{phrase: "бальзам", tags: []string{"herbal", "digestif"}, kinds: []string{"liqueur"}},
	{phrase: "настойка", tags: []string{"herbal"}, kinds: []string{"liqueur"}},
	{phrase: "наливка", tags: []string{"herbal", "sweet"}, kinds: []string{"liqueur", "bitter"}},
	{phrase: "сидр", kinds: []string{"cider"}},
	{phrase: "яблочный сидр", tags: []string{"apple"}, kinds: []string{"cider"}},
	{phrase: "яблочный", tags: []string{"apple"}},
	{phrase: "грушевый", tags: []string{"pear"}},
	{phrase: "вишневый", tags: []string{"cherry"}},
	{phrase: "просекко", tags: []string{"prosecco"}, kinds: []string{"champagne"}},
	{phrase: "кава", tags: []string{"sparkling"}, kinds: []string{"champagne"}},
	{phrase: "асти", tags: []string{"sweet", "sparkling"}, kinds: []string{"champagne"}},
	{phrase: "вермут", tags: []string{"aperitif"}, kinds: []string{"vermouth"}},
	{phrase: "портвейн", tags: []string{"dessert"}, kinds: []string{"vermouth"}},
	{phrase: "херес", tags: []string{"aperitif", "sherry"}, kinds: []string{"vermouth"}},
	{phrase: "мадера", tags: []string{"dessert"}, kinds: []string{"vermouth"}},
	{phrase: "глинтвейн", tags: []string{"red", "winter"}, kinds: []string{"wine"}},
	{phrase: "саке", tags: []string{"sushi"}, kinds: []string{"sake"}},
	{phrase: "медовуха", tags: []string{"honey", "sweet"}, kinds: []string{"mead"}},
	{phrase: "биттер", tags: []string{"bitter", "herbal"}, kinds: []string{"bitter"}},
	{phrase: "амаро", tags: []string{"bitter"}, kinds: []string{"bitter"}},
	{phrase: "фернет", tags: []string{"bitter", "digestif"}, kinds: []string{"bitter"}},
	{phrase: "мескаль", tags: []string{"cocktail", "mezcal"}, kinds: []string{"tequila"}},
	{phrase: "бренди", tags: []string{"aged"}, kinds: []string{"spirits", "cognac"}},
	{phrase: "скотч", tags: []string{"oak"}, kinds: []string{"spirits", "whiskey"}},

	// Wine and beer styles in Cyrillic, matched against catalog names.
	{phrase: "бордо", tags: []string{"bordeaux"}, kinds: []string{"wine"}},
	{phrase: "кьянти", tags: []string{"chianti"}, kinds: []string{"wine"}},
	{phrase: "риоха", tags: []string{"rioja"}, kinds: []string{"wine"}},
	{phrase: "мальбек", tags: []string{"malbec"}, kinds: []string{"wine"}},
	{phrase: "каберне", tags: []string{"cabernet"}, kinds: []string{"wine"}},
	{phrase: "совиньон", tags: []string{"sauvignon"}, kinds: []string{"wine"}},
	{phrase: "пино", tags: []string{"pinot"}, kinds: []string{"wine"}},
	{phrase: "нуар", tags: []string{"noir"}, kinds: []string{"wine"}},
	{phrase: "санджовезе", tags: []string{"sangiovese"}, kinds: []string{"wine"}},
	{phrase: "мукузани", tags: []string{"mukuzani"}, kinds: []string{"wine"}},
	{phrase: "шабли", tags: []string{"chablis"}, kinds: []string{"wine"}},
	{phrase: "рислинг", tags: []string{"riesling"}, kinds: []string{"wine"}},
	{phrase: "пилснер", tags: []string{"pilsner"}, kinds: []string{"beer"}},
	{phrase: "вайсбир", tags: []string{"weissbier"}, kinds: []string{"beer"}},

	// Food pairing, RU.
	{phrase: "к мясу", tags: []string{"red", "dinner"}, kinds: []string{"wine"}},
	{phrase: "к стейку", tags: []string{"red", "dinner"}, kinds: []string{"wine"}},
	{phrase: "стейк", tags: []string{"red", "dinner"}},
	{phrase: "мясо", tags: []string{"red", "dinner"}},
	{phrase: "к рыбе", tags: []string{"white", "fish"}, kinds: []string{"wine"}},
	{phrase: "рыба", tags: []string{"fish", "white"}},
	{phrase: "морепродукты", tags: []string{"white", "fish"}},
	{phrase: "к ужину", tags: []string{"dinner"}, occasions: []string{"dinner"}},
	{phrase: "ужин", tags: []string{"dinner"}, occasions: []string{"dinner"}},
	{phrase: "к обеду", tags: []string{"dinner"}},
	{phrase: "к десерту", tags: []string{"dessert", "sweet"}},
	{phrase: "десерт", tags: []string{"dessert", "sweet"}},
	{phrase: "к сыру", tags: []string{"dinner"}},
	{phrase: "к шашлыку", tags: []string{"bbq"}},
	{phrase: "шашлык", tags: []string{"bbq"}},
	{phrase: "барбекю", tags: []string{"bbq"}},
	{phrase: "к пицце", tags: []string{"party"}},
	{phrase: "пицца", tags: []string{"party"}},
	{phrase: "футбол", tags: []string{"party"}, kinds: []string{"beer"}},
	{phrase: "закуска", tags: []string{"party"}},

	// Occasions, RU.
	{phrase: "вечер с друзьями", tags: []string{"party", "friends"}, occasions: []string{"party"}},
	{phrase: "с друзьями", tags: []string{"party", "friends"}, occasions: []string{"party"}},
	{phrase: "друзья", tags: []string{"friends"}, occasions: []string{"party"}},
	{phrase: "вечеринка", tags: []string{"party"}, occasions: []string{"party"}},
	{phrase: "тусовка", tags: []string{"party"}, occasions: []string{"party"}},
	{phrase: "веселье", tags: []string{"party", "festive"}, occasions: []string{"party"}},
	{
		phrase:    "день рождения",
		tags:      []string{"celebration", "gift", "party"},
		occasions: []string{"celebration", "gift", "party"},
	},
	{
		phrase:    "юбилей",
		tags:      []string{"celebration", "gift", "premium"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "свадьба",
		tags:      []string{"wedding", "celebration"},
		occasions: []string{"wedding", "celebration"},
	},
	{phrase: "годовщина", tags: []string{"wedding", "celebration"}, occasions: []string{"wedding"}},
	{
		phrase:    "праздник",
		tags:      []string{"celebration", "festive"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "новый год",
		tags:      []string{"holiday", "celebration", "sparkling"},
		occasions: []string{"holiday", "celebration"},
	},
	{phrase: "рождество", tags: []string{"holiday", "celebration"}, occasions: []string{"holiday"}},
	{
		phrase:    "романтический вечер",
		tags:      []string{"evening", "dinner"},
		occasions: []string{"evening", "dinner"},
	},
	{phrase: "романтический", tags: []string{"evening", "dinner"}, occasions: []string{"evening"}},
	{phrase: "романтика", tags: []string{"evening"}, occasions: []string{"evening"}},
	{
		phrase:    "свидание",
		tags:      []string{"evening", "dinner"},
		occasions: []string{"evening", "dinner"},
	},
	{phrase: "подарок", tags: []string{"gift", "premium"}, occasions: []string{"gift"}},
	{phrase: "в подарок", tags: []string{"gift", "premium"}, occasions: []string{"gift"}},
	{phrase: "подарочный", tags: []string{"gift", "premium"}, occasions: []string{"gift"}},
	{
		phrase: "подарок начальнику", tags: []string{"gift", "premium"},
		kinds:     []string{"spirits"},
		occasions: []string{"gift"},
	},
	{phrase: "сюрприз", tags: []string{"gift", "celebration"}, occasions: []string{"gift"}},
	{phrase: "пикник", tags: []string{"picnic", "summer"}, occasions: []string{"picnic"}},
	{phrase: "на природу", tags: []string{"picnic", "summer"}, occasions: []string{"picnic"}},
	{phrase: "природа", tags: []string{"picnic", "summer"}},
	{phrase: "дача", tags: []string{"friends", "bbq"}},
	{phrase: "лето", tags: []string{"summer", "light"}},
	{phrase: "жара", tags: []string{"refreshing", "summer", "light"}},
	{phrase: "зима", tags: []string{"winter"}},
	{phrase: "зимний", tags: []string{"winter"}},
	{phrase: "вечер", tags: []string{"evening"}, occasions: []string{"evening"}},
	{phrase: "аперитив", tags: []string{"aperitif"}},
	{phrase: "дижестив", tags: []string{"digestif", "neat"}},
	{phrase: "коктейль", tags: []string{"cocktail"}},
	{phrase: "для коктейлей", tags: []string{"cocktail"}},
	{phrase: "коктейлей", tags: []string{"cocktail"}},
	{phrase: "бар", tags: []string{"bar", "cocktail"}},
	{phrase: "дегустация", tags: []string{"sipping", "neat", "collector"}},
	{phrase: "коллекционное", tags: []string{"collector", "reserve", "premium"}},
	{phrase: "коллекция", tags: []string{"collector"}},
	{phrase: "марочное", tags: []string{"reserve", "gift"}},
	{phrase: "раритет", tags: []string{"collector", "reserve"}},
	{phrase: "согревающее", tags: []string{"strong", "winter"}},
	{phrase: "премиум", tags: []string{"premium"}},
	{phrase: "дорогое", tags: []string{"premium", "gift"}},
	{phrase: "элитное", tags: []string{"premium", "collector"}},
	{phrase: "старый", tags: []string{"aged", "reserve"}},
	{phrase: "старое", tags: []string{"aged", "reserve"}},
	{phrase: "слабоалкогольный", tags: []string{"low-alcohol", "light"}},
	{phrase: "безалкогольный", tags: []string{"low-alcohol", "light"}},
	{phrase: "после ужина", tags: []string{"digestif"}},

	// Moods, RU: zero-product-hint queries still rank sensibly TEI-down.
	// Single tokens cover inflections via stemming (устал/устала/усталость
	// share a stem); distinct stems get their own row.
	{phrase: "грустно", tags: []string{"red", "smooth", "evening"}, occasions: []string{"evening"}},
	{phrase: "грусть", tags: []string{"red", "smooth", "evening"}, occasions: []string{"evening"}},
	{phrase: "тоска", tags: []string{"red", "smooth", "evening"}, occasions: []string{"evening"}},
	{
		phrase:    "печально",
		tags:      []string{"red", "smooth", "evening"},
		occasions: []string{"evening"},
	},
	{phrase: "печаль", tags: []string{"red", "smooth", "evening"}, occasions: []string{"evening"}},
	{
		phrase:    "плохое настроение",
		tags:      []string{"red", "smooth", "evening"},
		occasions: []string{"evening"},
	},
	{phrase: "скучно", tags: []string{"party", "friends", "festive"}, occasions: []string{"party"}},
	{phrase: "скука", tags: []string{"party", "friends", "festive"}, occasions: []string{"party"}},
	{phrase: "весело", tags: []string{"party", "festive"}, occasions: []string{"party"}},
	{phrase: "устал", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{
		phrase:    "после работы",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{
		phrase:    "тяжелый день",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{
		phrase:    "расслабиться",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{
		phrase:    "отдохнуть",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{phrase: "отдых", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{phrase: "релакс", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{phrase: "нервы", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{phrase: "стресс", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{phrase: "тишина", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{
		phrase:    "вечер тишины",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{
		phrase:    "тихий вечер",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{
		phrase:    "спокойный вечер",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{
		phrase:    "хорошее настроение",
		tags:      []string{"celebration", "festive", "sparkling"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "отличное настроение",
		tags:      []string{"celebration", "festive", "sparkling"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "поднять настроение",
		tags:      []string{"celebration", "festive", "sparkling"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "радость",
		tags:      []string{"celebration", "festive"},
		occasions: []string{"celebration"},
	},

	// English mirror.
	{phrase: "dry", tags: []string{"dry"}},
	{phrase: "red", tags: []string{"red"}},
	{phrase: "white", tags: []string{"white"}},
	{phrase: "rose", tags: []string{"rose"}},
	{phrase: "sweet", tags: []string{"sweet", "dessert"}},
	{phrase: "brut", tags: []string{"brut"}},
	{phrase: "sparkling", tags: []string{"sparkling"}},
	{phrase: "light", tags: []string{"light"}},
	{phrase: "crisp", tags: []string{"crisp"}},
	{phrase: "smooth", tags: []string{"smooth"}},
	{phrase: "strong", tags: []string{"strong"}},
	{phrase: "oak", tags: []string{"oak"}},
	{phrase: "oaky", tags: []string{"oak"}},
	{phrase: "aged", tags: []string{"aged"}},
	{phrase: "fruity", tags: []string{"fruity"}},
	{phrase: "citrus", tags: []string{"citrus"}},
	{phrase: "herbal", tags: []string{"herbal"}},
	{phrase: "hoppy", tags: []string{"hoppy"}},
	{phrase: "malty", tags: []string{"malty"}},
	{phrase: "dark", tags: []string{"dark"}},
	{phrase: "cream", tags: []string{"cream"}},
	{phrase: "coffee", tags: []string{"coffee"}},
	{phrase: "vanilla", tags: []string{"vanilla"}},
	{phrase: "tannin", tags: []string{"tannin"}},
	{phrase: "wine", kinds: []string{"wine"}},
	{phrase: "red wine", tags: []string{"red"}, kinds: []string{"wine"}},
	{phrase: "white wine", tags: []string{"white"}, kinds: []string{"wine"}},
	{phrase: "beer", kinds: []string{"beer"}},
	{phrase: "lager", tags: []string{"lager"}, kinds: []string{"beer"}},
	{phrase: "ipa", tags: []string{"ipa", "hoppy", "craft"}, kinds: []string{"beer"}},
	{phrase: "stout", tags: []string{"dark"}, kinds: []string{"beer"}},
	{phrase: "porter", tags: []string{"dark"}, kinds: []string{"beer"}},
	{phrase: "ale", tags: []string{"craft"}, kinds: []string{"beer"}},
	{phrase: "whisky", tags: []string{"oak"}, kinds: []string{"spirits"}},
	{phrase: "whiskey", tags: []string{"oak"}, kinds: []string{"spirits"}},
	{phrase: "bourbon", tags: []string{"oak"}, kinds: []string{"spirits"}},
	{phrase: "vodka", kinds: []string{"spirits"}},
	{phrase: "cognac", tags: []string{"aged"}, kinds: []string{"spirits"}},
	{phrase: "rum", tags: []string{"cocktail"}, kinds: []string{"spirits"}},
	{phrase: "gin", tags: []string{"herbal", "cocktail"}, kinds: []string{"spirits"}},
	{phrase: "tequila", tags: []string{"party"}, kinds: []string{"spirits"}},
	{phrase: "vermouth", tags: []string{"aperitif"}, kinds: []string{"vermouth"}},
	{phrase: "port", tags: []string{"dessert"}, kinds: []string{"vermouth"}},
	{phrase: "sherry", tags: []string{"aperitif", "sherry"}, kinds: []string{"vermouth"}},
	{phrase: "madeira", tags: []string{"dessert"}, kinds: []string{"vermouth"}},
	{phrase: "sake", tags: []string{"sushi"}, kinds: []string{"sake"}},
	{phrase: "mead", tags: []string{"honey", "sweet"}, kinds: []string{"mead"}},
	{phrase: "mulled wine", tags: []string{"red", "winter"}, kinds: []string{"wine"}},
	{phrase: "bitter", tags: []string{"bitter"}, kinds: []string{"bitter"}},
	{phrase: "amaro", tags: []string{"bitter"}, kinds: []string{"bitter"}},
	{phrase: "fernet", tags: []string{"bitter", "digestif"}, kinds: []string{"bitter"}},
	{phrase: "mezcal", tags: []string{"cocktail", "mezcal"}, kinds: []string{"tequila"}},
	{phrase: "brandy", tags: []string{"aged"}, kinds: []string{"spirits", "cognac"}},
	{phrase: "scotch", tags: []string{"oak"}, kinds: []string{"spirits", "whiskey"}},
	{phrase: "liqueur", tags: []string{"sweet", "dessert"}, kinds: []string{"liqueur"}},
	{phrase: "cider", kinds: []string{"cider"}},
	{phrase: "nalivka", tags: []string{"herbal", "sweet"}, kinds: []string{"liqueur", "bitter"}},
	{phrase: "apple", tags: []string{"apple"}},
	{phrase: "pear", tags: []string{"pear"}},
	{phrase: "cherry", tags: []string{"cherry"}},
	{phrase: "low alcohol", tags: []string{"low-alcohol"}},
	{phrase: "champagne", tags: []string{"sparkling"}, kinds: []string{"champagne"}},
	{phrase: "prosecco", tags: []string{"prosecco"}, kinds: []string{"champagne"}},
	{phrase: "gift", tags: []string{"gift"}, occasions: []string{"gift"}},
	{phrase: "premium", tags: []string{"premium"}},
	{phrase: "party", tags: []string{"party"}, occasions: []string{"party"}},
	{phrase: "friends", tags: []string{"friends"}, occasions: []string{"party"}},
	{phrase: "dinner", tags: []string{"dinner"}, occasions: []string{"dinner"}},
	{phrase: "celebration", tags: []string{"celebration"}, occasions: []string{"celebration"}},
	{phrase: "wedding", tags: []string{"wedding"}, occasions: []string{"wedding", "celebration"}},
	{phrase: "holiday", tags: []string{"holiday"}, occasions: []string{"holiday"}},
	{phrase: "picnic", tags: []string{"picnic"}, occasions: []string{"picnic"}},
	{phrase: "summer", tags: []string{"summer"}},
	{phrase: "winter", tags: []string{"winter"}},
	{phrase: "evening", tags: []string{"evening"}, occasions: []string{"evening"}},
	{phrase: "cocktail", tags: []string{"cocktail"}},
	{phrase: "dessert", tags: []string{"dessert", "sweet"}},
	{phrase: "bbq", tags: []string{"bbq"}},
	{phrase: "fish", tags: []string{"fish", "white"}},
	{phrase: "meat", tags: []string{"red", "dinner"}},
	{phrase: "date", tags: []string{"evening", "dinner"}, occasions: []string{"evening", "dinner"}},
	{
		phrase:    "date night",
		tags:      []string{"evening", "dinner"},
		occasions: []string{"evening", "dinner"},
	},
	{
		phrase:    "birthday",
		tags:      []string{"celebration", "gift", "party"},
		occasions: []string{"celebration", "gift", "party"},
	},
	{phrase: "romantic", tags: []string{"evening", "dinner"}, occasions: []string{"evening"}},
	// Moods, EN: best-effort English mirrors of the RU mood rows.
	{phrase: "sad", tags: []string{"red", "smooth", "evening"}, occasions: []string{"evening"}},
	{phrase: "bored", tags: []string{"party", "friends", "festive"}, occasions: []string{"party"}},
	{phrase: "tired", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{phrase: "relax", tags: []string{"smooth", "soft", "evening"}, occasions: []string{"evening"}},
	{phrase: "happy", tags: []string{"celebration", "festive"}, occasions: []string{"celebration"}},
	{
		phrase:    "celebrate",
		tags:      []string{"celebration", "festive", "sparkling"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "good mood",
		tags:      []string{"celebration", "festive"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "great mood",
		tags:      []string{"celebration", "festive"},
		occasions: []string{"celebration"},
	},
	{
		phrase:    "quiet evening",
		tags:      []string{"smooth", "soft", "evening"},
		occasions: []string{"evening"},
	},
	{phrase: "calm", tags: []string{"smooth", "soft"}, occasions: []string{"evening"}},
}

// vibeStopWords drops noise tokens before token-level matching.
// Phrase matching keeps them (e.g. "вечер с друзьями").
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeStopWords = map[string]bool{
	"к": true, "ко": true, "с": true, "со": true, "в": true, "во": true,
	"на": true, "о": true, "об": true, "от": true, "до": true, "по": true,
	"из": true, "у": true, "а": true, "но": true, "или": true, "и": true,
	"же": true, "ли": true, "бы": true, "не": true, "ни": true, "для": true,
	"как": true, "что": true, "это": true, "под": true, "над": true,
	"при": true, "без": true, "через": true, "между": true, "все": true,
	"там": true, "тут": true, "здесь": true, "вот": true, "такой": true,
	"такая": true, "такое": true, "нибудь": true, "то": true, "тоже": true,
	"только": true, "уже": true, "еще": true, "можно": true, "надо": true,
	"хочу": true, "подскажите": true, "посоветуйте": true, "пожалуйста": true,
	"the": true, "a": true, "an": true, "and": true, "or": true, "for": true,
	"to": true, "with": true, "of": true, "in": true, "on": true, "at": true,
	"is": true, "it": true, "are": true, "as": true, "by": true,
	"from": true, "that": true, "this": true, "these": true, "those": true,
	"some": true, "any": true, "something": true, "anything": true,
	"please": true, "like": true, "just": true, "want": true, "need": true,
	"me": true, "my": true, "i": true, "you": true, "we": true,
	"suggest": true, "recommend": true,
}

// vibeIsStop reports whether a normalized token carries no meaning.
func vibeIsStop(token string) bool {
	return vibeStopWords[token]
}

// vibeSplit lowercases, maps ё->e and splits on anything that is not a
// letter or a digit. Stop-words are kept: phrase matching needs them.
func vibeSplit(text string) []string {
	lowered := strings.ToLower(text)
	lowered = strings.ReplaceAll(lowered, "ё", "е")
	fields := strings.FieldsFunc(lowered, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f != "" {
			out = append(out, f)
		}
	}

	return out
}

// vibeTokenize normalizes a free-form vibe query into tokens.
func vibeTokenize(text string) []string {
	return vibeSplit(text)
}

// vibeRuSuffixes are stripped (longest match wins) for cheap Russian
// stemming without external dependencies.
//
//nolint:gochecknoglobals // Lookup table, never mutated.
var vibeRuSuffixes = []string{
	"иями", "ями", "ами", "ией",
	"ого", "его", "ому", "ему", "ыми", "ими",
	"ая", "яя", "ое", "ее", "ые", "ие", "ых", "их", "нее",
	"ой", "ей", "ий", "ый", "ую", "юю", "ым", "им", "ом", "ем",
	"ов", "ев", "ах", "ях", "ам", "ям",
	"ать", "ять", "еть", "ить",
	"ость",
	"ут", "ют", "ат", "ят",
	"а", "я", "у", "ю", "о", "е", "ы", "и", "ь", "й",
}

// vibeStemWord reduces a token to a coarse stem. Russian tokens lose one
// inflectional suffix (longest match, stem of at least 3 runes) plus a
// trailing soft sign; English tokens lose a simple plural/verb ending.
func vibeStemWord(token string) string {
	if hasCyrillic(token) {
		return vibeStemRU(token)
	}

	return vibeStemEN(token)
}

func hasCyrillic(s string) bool {
	for _, r := range s {
		if r >= 0x400 && r <= 0x4FF {
			return true
		}
	}

	return false
}

func vibeStemRU(w string) string {
	best := ""
	for _, suf := range vibeRuSuffixes {
		if strings.HasSuffix(w, suf) && len(suf) > len(best) {
			if len([]rune(strings.TrimSuffix(w, suf))) >= 3 {
				best = suf
			}
		}
	}
	if best != "" {
		w = strings.TrimSuffix(w, best)
	}
	// "друзья" -> "друзь" and "друзей" -> "друз" converge here.
	if strings.HasSuffix(w, "ь") && len([]rune(w)) > 3 {
		w = strings.TrimSuffix(w, "ь")
	}

	return w
}

func vibeStemEN(w string) string {
	lower := strings.ToLower(w)
	switch {
	case strings.HasSuffix(lower, "ies") && len(lower) > 5:

		return lower[:len(lower)-3] + "y"
	case strings.HasSuffix(lower, "ing") && len(lower) > 6:

		return lower[:len(lower)-3]
	case strings.HasSuffix(lower, "ed") && len(lower) > 5:

		return lower[:len(lower)-2]
	case strings.HasSuffix(lower, "es") && len(lower) > 5:

		return lower[:len(lower)-2]
	case strings.HasSuffix(lower, "s") && len(lower) > 4 && !strings.HasSuffix(lower, "ss"):

		return lower[:len(lower)-1]
	default:

		return lower
	}
}

// vibeEntryIndex is the precomputed match form of one dictionary row.
type vibeEntryIndex struct {
	entry  vibeDictEntry
	tokens []string
	stems  []string
	joined string
	single bool
}

// vibeDictIndex holds every row in stemmed match form.
//
//nolint:gochecknoglobals // Read-only precomputed index.
var vibeDictIndex = func() []vibeEntryIndex {
	idx := make([]vibeEntryIndex, 0, len(vibeDictEntries))
	for _, e := range vibeDictEntries {
		toks := vibeSplit(e.phrase)
		stems := make([]string, 0, len(toks))
		for _, t := range toks {
			stems = append(stems, vibeStemWord(t))
		}
		idx = append(idx, vibeEntryIndex{
			entry:  e,
			tokens: toks,
			stems:  stems,
			joined: strings.Join(stems, " "),
			single: len(toks) == 1,
		})
	}

	return idx
}()

// vibeExpanded is the catalog vocabulary implied by a query.
type vibeExpanded struct {
	tags      []string
	kinds     []string
	occasions []string
	phrases   []string
}

func containsFold(list []string, s string) bool {
	for _, v := range list {
		if strings.EqualFold(v, s) {
			return true
		}
	}

	return false
}

// vibeTokenMatches reports whether a query token matches a single-word
// dictionary row: exact stem hit first, then a guarded prefix fallback for
// consonant alternations (подарок/подарки). The bar is deliberately high so
// short words never match inside unrelated longer ones (ром/романтический).
func vibeTokenMatches(rawToken, stemToken, rawEntry, stemEntry string) bool {
	if stemToken == stemEntry {
		return true
	}
	prefix := commonPrefixRunes(stemToken, stemEntry)
	if prefix >= 5 {
		return true
	}
	if prefix >= 4 &&
		(strings.Contains(rawToken, stemEntry) || strings.Contains(rawEntry, stemToken)) {
		return true
	}

	return false
}

func commonPrefixRunes(a, b string) int {
	ar, br := []rune(a), []rune(b)
	n := 0
	for n < len(ar) && n < len(br) && ar[n] == br[n] {
		n++
	}

	return n
}

// vibeExpand maps a raw query to catalog vocabulary.
func vibeExpand(text string) vibeExpanded {
	return vibeExpandWords(vibeSplit(text))
}

// vibeExpandWords maps pre-split normalized tokens to catalog vocabulary.
// It merges the per-word analysis into one flat expansion.
func vibeExpandWords(words []string) vibeExpanded {
	an := vibeAnalyzeWords(words)
	var exp vibeExpanded
	for _, w := range an.words {
		for _, t := range w.tags {
			if !containsFold(exp.tags, t) {
				exp.tags = append(exp.tags, t)
			}
		}
	}
	exp.kinds = an.kinds
	exp.occasions = an.occasions
	exp.phrases = an.phrases

	return exp
}

// vibeWordExp is one query word plus the catalog tags implied for it.
type vibeWordExp struct {
	word string
	tags []string
}

// vibeAnalyzed is a query broken into per-word expansions plus the
// query-level kinds, occasions and matched phrases (for the reason).
type vibeAnalyzed struct {
	words     []vibeWordExp
	kinds     []string
	occasions []string
	phrases   []string
}

// vibeAnalyzeWords expands every query word separately: single-word rows
// match by token, multi-word phrases by contiguous stem subsequence, with
// the phrase tags attributed to the covered words. Scoring then takes the
// best hit per word, so one word with a broad expansion cannot outscore
// two words with precise hits.
func vibeAnalyzeWords(words []string) vibeAnalyzed {
	var an vibeAnalyzed
	stems := make([]string, 0, len(words))
	for _, w := range words {
		stems = append(stems, vibeStemWord(w))
	}
	tagsPerPos := make([][]string, len(words))
	addTags := func(pos int, tags []string) {
		for _, t := range tags {
			if !containsFold(tagsPerPos[pos], t) {
				tagsPerPos[pos] = append(tagsPerPos[pos], t)
			}
		}
	}
	matched := map[int]bool{}
	for i, w := range words {
		if w == "" || vibeIsStop(w) {
			continue
		}
		for _, ei := range vibeMatchToken(w, stems[i]) {
			addTags(i, vibeDictIndex[ei].entry.tags)
			matched[ei] = true
		}
	}
	vibeMatchPhrases(stems, addTags, matched)
	vibeMergeMatched(&an, matched)
	for i, w := range words {
		if w == "" || vibeIsStop(w) {
			continue
		}
		an.words = append(an.words, vibeWordExp{word: w, tags: tagsPerPos[i]})
	}

	return an
}

// vibeMatchPhrases attributes every multi-word dictionary phrase found as
// a contiguous stem subsequence to the covered word positions.
func vibeMatchPhrases(stems []string, addTags func(pos int, tags []string), matched map[int]bool) {
	for ei, idx := range vibeDictIndex {
		if idx.single || idx.joined == "" {
			continue
		}
		starts := findStemSubseq(stems, idx.stems)
		if len(starts) == 0 {
			continue
		}
		matched[ei] = true
		for _, s := range starts {
			for k := range idx.stems {
				addTags(s+k, idx.entry.tags)
			}
		}
	}
}

// vibeMergeMatched folds every matched row's kinds, occasions and phrase
// into the analysis, in dictionary order for determinism.
func vibeMergeMatched(an *vibeAnalyzed, matched map[int]bool) {
	for ei, idx := range vibeDictIndex {
		if !matched[ei] {
			continue
		}
		for _, k := range idx.entry.kinds {
			if !containsFold(an.kinds, k) {
				an.kinds = append(an.kinds, k)
			}
		}
		for _, o := range idx.entry.occasions {
			if !containsFold(an.occasions, o) {
				an.occasions = append(an.occasions, o)
			}
		}
		an.phrases = append(an.phrases, idx.entry.phrase)
	}
}

// vibeMatchToken returns single-word dictionary rows matching one query
// token: exact/stem hits first, fuzzy typo tolerance when nothing matched
// (never for short tokens: вино/пиво differ by one letter).
func vibeMatchToken(word, stem string) []int {
	var hits []int
	for ei, idx := range vibeDictIndex {
		if !idx.single {
			continue
		}
		if vibeTokenMatches(word, stem, idx.tokens[0], idx.stems[0]) {
			hits = append(hits, ei)
		}
	}
	if len(hits) == 0 {
		hits = vibeFuzzyEntries(word)
	}

	return hits
}

// findStemSubseq returns every start position where needle occurs as a
// contiguous subsequence of haystack.
func findStemSubseq(haystack, needle []string) []int {
	var out []int
	if len(needle) == 0 || len(needle) > len(haystack) {
		return out
	}
	for s := 0; s+len(needle) <= len(haystack); s++ {
		ok := true
		for k := range needle {
			if haystack[s+k] != needle[k] {
				ok = false

				break
			}
		}
		if ok {
			out = append(out, s)
		}
	}

	return out
}

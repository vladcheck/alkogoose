package gateway

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/vladcheck/alkogoose/internal/auth"
	"github.com/vladcheck/alkogoose/internal/store"
)

// Keep eligibility cases independent of changes to the demo assortment and model output.
func TestVibeLanguageAcceptance(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	for _, p := range []store.Product{
		{SKU: "wine-dry", Name: "Dry White Wine", Kind: "wine", PriceMinor: 150000, VintageYear: 2018},
		{SKU: "wine-sweet", Name: "Sweet Red Wine", Kind: "wine", PriceMinor: 130000, VintageYear: 2020},
		{SKU: "wine-costly", Name: "Dry Reserve Wine", Kind: "wine", PriceMinor: 200100, VintageYear: 2018},
		{SKU: "beer-dark", Name: "Dark Stout", Kind: "beer", PriceMinor: 50000, AbvBp: 550},
		{SKU: "beer-light", Name: "Light Lager", Kind: "beer", PriceMinor: 45000, AbvBp: 400},
		{SKU: "beer-strong", Name: "Dark Strong Porter", Kind: "beer", PriceMinor: 55000, AbvBp: 600},
		{SKU: "beer-unknown", Name: "Unlabelled Beer", Kind: "beer", PriceMinor: 30000},
		{SKU: "cider-dry", Name: "Dry Pear Cider", Kind: "cider", PriceMinor: 80000, AbvBp: 390},
		{SKU: "cider-sweet", Name: "Sweet Apple Cider", Kind: "cider", PriceMinor: 120000, AbvBp: 520},
		{SKU: "liqueur-cream", Name: "Cream Liqueur", Kind: "liqueur", PriceMinor: 150000, AbvBp: 1500},
		{SKU: "liqueur-coffee", Name: "Coffee Liqueur", Kind: "liqueur", PriceMinor: 180000, AbvBp: 1800},
		{SKU: "spirit-gin", Name: "London Dry Gin", Kind: "gin", PriceMinor: 210000, AbvBp: 4000},
		{SKU: "spirit-whisky", Name: "Highland Whisky", Kind: "spirits", PriceMinor: 270000, AbvBp: 4200},
		{SKU: "port", Name: "Ruby Port", Kind: "vermouth", PriceMinor: 220000, AbvBp: 1900},
		{SKU: "sherry", Name: "Fino Sherry", Kind: "vermouth", PriceMinor: 210000, AbvBp: 1700},
		{SKU: "sake", Name: "Junmai Sake", Kind: "sake", PriceMinor: 110000, AbvBp: 1500},
	} {
		p.Currency, p.InStock = "RUB", true
		st.SeedProduct(p)
	}
	st.SeedShops()
	s := New(st, auth.NewManager("vibe-language-test"), "vibe-language-webhook")
	liqueurs := []string{"Cream Liqueur", "Coffee Liqueur"}
	cases := []struct {
		text, explanation string
		allow, deny       []string
		preferred         []string
	}{
		{text: "терпеть не могу ликёры", deny: liqueurs},
		{text: "Ликёр я не переношу", deny: liqueurs},
		{text: "ненавижу ликер", deny: liqueurs},
		{text: "не люблю ликер", deny: liqueurs},
		{text: "люблю ликер", allow: liqueurs},
		{text: "Что-нибудь к ужину без вина, пива и виски", allow: []string{
			"Dry Pear Cider", "Sweet Apple Cider", "Cream Liqueur", "Coffee Liqueur",
			"London Dry Gin", "Ruby Port", "Fino Sherry", "Junmai Sake",
		}},
		{text: "ни вина, ни пива", allow: []string{
			"Dry Pear Cider", "Sweet Apple Cider", "Cream Liqueur", "Coffee Liqueur",
			"London Dry Gin", "Highland Whisky", "Ruby Port", "Fino Sherry", "Junmai Sake",
		}},
		{text: "Любой ликёр, только не кофейный", allow: []string{"Cream Liqueur"}},
		{text: "не люблю тёмное пиво, светлое можно", allow: []string{"Light Lager"}},
		{text: "Джин без виски", allow: []string{"London Dry Gin"}},
		{text: "креплёное, кроме портвейна", allow: []string{"Fino Sherry"}},
		{
			text:  "сухое вино или сладкий сидр, до 1 500 ₽",
			allow: []string{"Dry White Wine", "Sweet Apple Cider"},
		},
		{text: "Не только вино, но и сидр", allow: []string{
			"Dry White Wine",
			"Sweet Red Wine",
			"Dry Reserve Wine",
			"Dry Pear Cider",
			"Sweet Apple Cider",
		}},
		{text: "я не против сидра", preferred: []string{"gin"}, allow: []string{"London Dry Gin"}},
		{
			text:        "я не против сидра, но без ликёра",
			preferred:   []string{"liqueur"},
			explanation: "ничего",
		},
		{
			text:  "Хочу пиво… хотя нет, лучше сидр",
			allow: []string{"Dry Pear Cider", "Sweet Apple Cider"},
		},
		{text: "только пиво, без пива", explanation: "противореч"},
		{text: "Я не люблю ликёры, но в подарок нужен сливочный", allow: []string{"Cream Liqueur"}},
		{text: "Розовый закат, хотелось бы чего-нибудь лёгкого"},
		{
			text: "До 1,5 тыс. ₽",
			deny: []string{
				"Dry Reserve Wine",
				"Coffee Liqueur",
				"London Dry Gin",
				"Highland Whisky",
				"Ruby Port",
				"Fino Sherry",
			},
		},
		{text: "от 800 до 1 500 ₽", allow: []string{
			"Dry Pear Cider",
			"Sweet Apple Cider",
			"Dry White Wine",
			"Sweet Red Wine",
			"Cream Liqueur",
			"Junmai Sake",
		}},
		{text: "пиво не крепче 5,5%", allow: []string{"Dark Stout", "Light Lager"}},
		{
			text:  "пиво от 4 до 6%",
			allow: []string{"Dark Stout", "Light Lager", "Dark Strong Porter"},
		},
		{
			text:  "не крепче 5,5%",
			allow: []string{"Dark Stout", "Light Lager", "Dry Pear Cider", "Sweet Apple Cider"},
		},
		{
			text:  "от 4 до 6%",
			allow: []string{"Dark Stout", "Light Lager", "Dark Strong Porter", "Sweet Apple Cider"},
		},
		{text: "пиво крепостью не более 5%", allow: []string{"Light Lager"}},
		{text: "2018 года за 2 000 ₽", allow: []string{"Dry White Wine"}},
		{text: "Только 0,0%", explanation: "крепост"},
		{text: "без молочных ингредиентов", explanation: "состав"},
		{text: "БЕЗ ликера", deny: liqueurs},
		{text: "без ликёров", deny: liqueurs},
		{text: "без ликёра!!!", deny: liqueurs},
		{text: "ненавижу лкиёр", deny: liqueurs},
		{text: "🦆🛸"},
		{text: "Саке до 100 ₽", explanation: "ничего"},
	}
	for _, tc := range cases {
		t.Run(tc.text, func(t *testing.T) {
			t.Parallel()
			res := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
				"vibe_text":       tc.text,
				"limit":           3,
				"preferred_kinds": tc.preferred,
			})
			if res.Code != http.StatusOK {
				t.Fatalf("HTTP %d: %s", res.Code, res.Body)
			}
			got := decodeRec(t, res.Body.Bytes())
			if tc.explanation != "" {
				if len(got.Items) != 0 ||
					!strings.Contains(strings.ToLower(got.Hint), tc.explanation) {
					t.Fatalf(
						"want no cards and explanation containing %q: %s",
						tc.explanation,
						res.Body,
					)
				}

				return
			}
			if len(got.Items) == 0 || len(got.Items) > 3 {
				t.Fatalf("want 1–3 eligible cards: %s", res.Body)
			}
			for _, item := range got.Items {
				name, _ := item.Card["name"].(string)
				if (len(tc.allow) != 0 && !slices.Contains(tc.allow, name)) ||
					slices.Contains(tc.deny, name) {
					t.Errorf(
						"unexpected recommendation %q; allowed %v, excluded %v",
						name,
						tc.allow,
						tc.deny,
					)
				}
			}
		})
	}
}

func TestVibeLanguageDoesNotSearchOtherShops(t *testing.T) {
	t.Parallel()
	st := store.NewMemory()
	p := st.SeedProduct(store.Product{
		SKU:          "sake",
		Name:         "Junmai Sake",
		Kind:         "sake",
		PriceMinor:   9900,
		Currency:     "RUB",
		InStock:      true,
		AbvMode:      "exact",
		NonAlcoholic: true,
	})
	st.SeedShops()
	s := New(st, auth.NewManager("vibe-stock-test"), "vibe-stock-webhook")
	token, _ := registerToken(t, s, "vibe-stock@example.org")
	shopID := pickShop(t, s, token)
	qty := st.StockOf(p.ID, shopID)
	if qty == 0 {
		t.Fatal("expected stock in the selected shop before purchase")
	}
	cart := doReq(t, s, http.MethodPut, "/v1/cart", token, map[string]any{
		"items": []any{map[string]any{"product_id": p.ID, "qty": qty}},
	})
	if cart.Code != http.StatusOK {
		t.Fatalf("cart: HTTP %d: %s", cart.Code, cart.Body)
	}
	orderID := createOrder(t, s, token)
	pay := doReq(t, s, http.MethodPost, "/v1/orders/"+orderID+"/pay", token, map[string]string{
		"provider": "stub",
	})
	if pay.Code != http.StatusOK {
		t.Fatalf("pay: HTTP %d: %s", pay.Code, pay.Body)
	}
	for _, shop := range st.ListShops() {
		rec := doReq(t, s, http.MethodPost, "/v1/vibe/recommendations", "", map[string]any{
			"vibe_text": "саке без алкоголя до 100 ₽",
			"shop_id":   shop.ID,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("vibe: HTTP %d: %s", rec.Code, rec.Body)
		}
		want := 1
		if shop.ID == shopID {
			want = 0
		}
		out := decodeRec(t, rec.Body.Bytes())
		if len(out.Items) != want || (want == 0 && out.Hint == "") {
			t.Errorf("shop %s: expected %d recommendations: %s", shop.Name, want, rec.Body)
		}
	}
}

package gateway

import (
	"net/http"

	"github.com/vladcheck/alkogoose/internal/store"
)

// resolveShopQuery validates ?shop_id against the roster: "" when absent,
// and writes 400 for unknown ids (shared by listing and detail).
func (s *Server) resolveShopQuery(w http.ResponseWriter, r *http.Request) (string, bool) {
	shopID := r.URL.Query().Get("shop_id")
	if shopID == "" {
		return "", true
	}
	for _, sh := range s.Store.ListShops() {
		if sh.ID == shopID {
			return shopID, true
		}
	}
	writeErr(w, http.StatusBadRequest, "bad_request", "unknown shop_id")

	return "", false
}

func (s *Server) handleCatalogList(w http.ResponseWriter, r *http.Request) {
	var f store.ProductFilter
	f.Kind = r.URL.Query().Get("kind")
	if f.Kind != "" && !validProductKind(f.Kind) {
		writeErr(w, http.StatusBadRequest, "bad_request", "unknown product kind")

		return
	}
	f.Brand = r.URL.Query().Get("brand")
	f.Query = r.URL.Query().Get("q")
	f.MinPrice = queryInt64(r, "min_price", 0, &f.HasMin)
	f.MaxPrice = queryInt64(r, "max_price", 0, &f.HasMax)
	f.MinAbv = queryInt(r, "min_abv", 0)
	f.MaxAbv = queryInt(r, "max_abv", 0)
	f.MinVintage = queryInt(r, "min_vintage", 0)
	f.MaxVintage = queryInt(r, "max_vintage", 0)
	// Shop-scoped listings attach per-card live stock hints for the picked
	// shop; unscoped listings carry no availability signals at all.
	shopID, ok := s.resolveShopQuery(w, r)
	if !ok {
		return
	}
	pageN := queryInt(r, "page", 1)
	size := queryInt(r, "page_size", 20)
	size = min(size, 100)
	if pageN < 1 {
		writeErr(w, http.StatusBadRequest, "bad_request", "page must be >= 1")

		return
	}
	items, total := s.Store.ListProducts(f, pageN, size)
	cards := make([]any, 0, len(items))
	for _, p := range items {
		card := toCard(p)
		if shopID != "" {
			have := s.Store.StockOf(p.ID, shopID)
			card["in_stock"] = p.InStock && have > 0
			card["stock_qty"] = have
		}
		cards = append(cards, card)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items": cards,
		"page":  map[string]any{"page": pageN, "page_size": size, "total": total},
	})
}

func (s *Server) handleCatalogGet(w http.ResponseWriter, r *http.Request) {
	p, err := s.Store.ProductByID(r.PathValue("id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", "product not found")

		return
	}
	// Shop-scoped detail carries the same live hints as the listing
	// (consistent with it); unknown shop_id is rejected like the listing.
	shopID, ok := s.resolveShopQuery(w, r)
	if !ok {
		return
	}
	detail := toDetail(p)
	if shopID != "" {
		have := s.Store.StockOf(p.ID, shopID)
		detail["in_stock"] = p.InStock && have > 0
		detail["stock_qty"] = have
		detail["shop_id"] = shopID
	}
	writeJSON(w, http.StatusOK, detail)
}

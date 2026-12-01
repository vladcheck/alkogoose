package gateway

import (
	"net/http"
	"strings"
)

// handleShopList serves the shop picker: the seeded roster in fixed
// fulfillment order, optionally filtered by a case-insensitive substring
// over name and address line and capped at limit (default 20, max 100).
func (s *Server) handleShopList(w http.ResponseWriter, r *http.Request) {
	s.Store.SeedShops()
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	limit := queryInt(r, "limit", 20)

	if limit < 1 {
		limit = 20
	}

	if limit > 100 {
		limit = 100
	}

	shops := make([]any, 0)

	for _, sh := range s.Store.ListShops() {
		if q != "" && !strings.Contains(strings.ToLower(sh.Name), q) &&
			!strings.Contains(strings.ToLower(sh.AddressLine), q) {
			continue
		}
		shops = append(shops, map[string]any{
			"id": sh.ID, "name": sh.Name,
			"address_line": sh.AddressLine, "city": sh.City,
		})
		if len(shops) >= limit {
			break
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{"shops": shops})
}

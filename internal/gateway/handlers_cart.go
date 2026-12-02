package gateway

import (
	"errors"
	"net/http"

	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) handleCartGet(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	writeJSON(w, http.StatusOK, s.cartView(u.ID))
}

func (s *Server) handleCartPut(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	var body struct {
		ShopID *string `json:"shop_id"`
		Items  []struct {
			ProductID string `json:"product_id"`
			Qty       int    `json:"qty"`
		} `json:"items"`
	}
	err := decodeJSON(r, &body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	if !s.switchCartShop(w, u.ID, body.ShopID) {
		return
	}
	lines, ok := cartPutLines(w, body.Items)
	if !ok {
		return
	}
	err = s.Store.ReplaceCart(u.ID, lines)
	if err != nil {
		writeReplaceCartErr(w, err)

		return
	}
	writeJSON(w, http.StatusOK, s.cartView(u.ID))
}

// switchCartShop applies the requested shop pick; it reports whether to continue.
func (s *Server) switchCartShop(w http.ResponseWriter, userID string, shopID *string) bool {
	if shopID == nil || *shopID == s.Store.CartShopOf(userID) {
		return true
	}
	err := s.Store.SetCartShop(userID, *shopID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "bad_request", "unknown shop_id")

			return false
		}
		writeErr(w, http.StatusInternalServerError, "internal", "cart store unavailable")

		return false
	}

	return true
}

// cartPutLines converts the raw items into store lines, rejecting blanks.
func cartPutLines(w http.ResponseWriter, items []struct {
	ProductID string `json:"product_id"`
	Qty       int    `json:"qty"`
},
) ([]store.CartLine, bool) {
	lines := make([]store.CartLine, 0, len(items))
	for _, it := range items {
		if it.ProductID == "" || it.Qty < 1 {
			writeErr(
				w,
				http.StatusBadRequest,
				"bad_request",
				"each item needs product_id and qty >= 1",
			)

			return nil, false
		}
		lines = append(lines, store.CartLine{ProductID: it.ProductID, Qty: it.Qty})
	}

	return lines, true
}

// writeReplaceCartErr maps the ReplaceCart failure to its HTTP response.
func writeReplaceCartErr(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusBadRequest, "bad_request", "unknown product_id")

		return
	}
	if shortage, ok := errors.AsType[*store.InsufficientStockError](err); ok {
		writeStockConflict(w, shortage.Items)

		return
	}
	writeErr(w, http.StatusInternalServerError, "internal", "cart store unavailable")
}

// handleCartShopSet picks the shop for the cart; switching shops wipes all
// lines (no carry-over). An empty shop_id clears the pick.
func (s *Server) handleCartShopSet(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	var body struct {
		ShopID string `json:"shop_id"`
	}
	err := decodeJSON(r, &body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	err = s.Store.SetCartShop(u.ID, body.ShopID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "bad_request", "unknown shop_id")

			return
		}
		writeErr(w, http.StatusInternalServerError, "internal", "cart store unavailable")

		return
	}
	writeJSON(w, http.StatusOK, s.cartView(u.ID))
}

// handleCartSync revalidates the cart against live shop stock (clamp
// over-qty, drop out-of-stock) and returns the before→after diff.
func (s *Server) handleCartSync(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	before, after, changes := s.Store.SyncCart(u.ID)
	toView := func(lines []store.CartLine) []any {
		out := make([]any, 0, len(lines))
		for _, l := range lines {
			out = append(out, map[string]any{"product_id": l.ProductID, "qty": l.Qty})
		}

		return out
	}
	diff := make([]any, 0, len(changes))
	for _, c := range changes {
		diff = append(diff, map[string]any{
			"product_id": c.ProductID, "before_qty": c.Before, "after_qty": c.After,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"shop_id": s.Store.CartShopOf(u.ID),
		"before":  toView(before),
		"after":   toView(after),
		"changes": diff,
		"cart":    s.cartView(u.ID),
	})
}

func (s *Server) handleCartClear(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")

		return
	}
	s.Store.ClearCart(u.ID)
	writeJSON(w, http.StatusOK, s.cartView(u.ID))
}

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
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	if body.ShopID != nil && *body.ShopID != s.Store.CartShopOf(u.ID) {
		if err := s.Store.SetCartShop(u.ID, *body.ShopID); err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeErr(w, http.StatusBadRequest, "bad_request", "unknown shop_id")

				return
			}
			writeErr(w, http.StatusBadRequest, "bad_request", err.Error())

			return
		}
	}
	lines := make([]store.CartLine, 0, len(body.Items))
	for _, it := range body.Items {
		if it.ProductID == "" || it.Qty < 1 {
			writeErr(
				w,
				http.StatusBadRequest,
				"bad_request",
				"each item needs product_id and qty >= 1",
			)

			return
		}
		lines = append(lines, store.CartLine{ProductID: it.ProductID, Qty: it.Qty})
	}
	if err := s.Store.ReplaceCart(u.ID, lines); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "bad_request", "unknown product_id")

			return
		}
		if shortage, ok := errors.AsType[*store.InsufficientStockError](err); ok {
			writeStockConflict(w, shortage.Items)

			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())

		return
	}
	writeJSON(w, http.StatusOK, s.cartView(u.ID))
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
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

		return
	}
	if err := s.Store.SetCartShop(u.ID, body.ShopID); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "bad_request", "unknown shop_id")

			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())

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

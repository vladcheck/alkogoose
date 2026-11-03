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
		Items []struct {
			ProductID string `json:"product_id"`
			Qty       int    `json:"qty"`
		} `json:"items"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	lines := make([]store.CartLine, 0, len(body.Items))
	for _, it := range body.Items {
		if it.ProductID == "" || it.Qty < 1 {
			writeErr(w, http.StatusBadRequest, "bad_request", "each item needs product_id and qty >= 1")
			return
		}
		lines = append(lines, store.CartLine{ProductID: it.ProductID, Qty: it.Qty})
	}
	if err := s.Store.ReplaceCart(u.ID, lines); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusBadRequest, "bad_request", "unknown product_id")
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.cartView(u.ID))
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

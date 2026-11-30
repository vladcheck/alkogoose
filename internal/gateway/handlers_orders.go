package gateway

import (
	"errors"
	"net/http"

	"github.com/vladcheck/alkogoose/internal/store"
)

// liveDeadLines recomputes the order's unfulfillable lines against live
// shop stock, so conflict responses name the dead lines with live counts.
func (s *Server) liveDeadLines(o store.Order) []store.StockShortage {
	var out []store.StockShortage
	for _, it := range o.Items {
		if have := s.Store.StockOf(it.ProductID, o.ShopID); have < it.Qty {
			out = append(out, store.StockShortage{ProductID: it.ProductID, Name: it.Name, Want: it.Qty, Have: have})
		}
	}
	return out
}

// writeStockConflict names the dead lines: an explicit, actionable error —
// never silent, never charged.
func writeStockConflict(w http.ResponseWriter, dead []store.StockShortage) {
	items := make([]any, 0, len(dead))
	for _, d := range dead {
		items = append(items, map[string]any{
			"product_id": d.ProductID, "name": d.Name,
			"want": d.Want, "have": d.Have,
		})
	}
	writeJSON(w, http.StatusConflict, map[string]any{
		"code": "stock_conflict", "message": "insufficient stock: first successful payment wins",
		"dead_lines": items,
	})
}

func (s *Server) handleOrderCreate(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	// Pickup checkout: no address input on the order path, the snapshot
	// comes from the picked shop; slot stays the pickup window.
	var body struct {
		Slot string `json:"slot"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	o, err := s.Store.CreateOrderFromCart(u.ID, body.Slot)
	if err != nil {
		if errors.Is(err, store.ErrEmptyCart) {
			writeErr(w, 422, "unprocessable", "cart is empty")
			return
		}
		if errors.Is(err, store.ErrNoShop) {
			writeJSON(w, 422, map[string]any{"code": "no_shop", "message": "pick a shop before checkout"})
			return
		}
		if errors.Is(err, store.ErrSlotBusy) {
			writeJSON(w, http.StatusConflict, map[string]any{"code": "slot_busy", "message": "slot is busy", "suggested_slot": s.Store.SuggestSlot(body.Slot)})
			return
		}
		var shortage *store.InsufficientStockError
		if errors.As(err, &shortage) {
			writeStockConflict(w, shortage.Items)
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toOrderView(o))
}

func (s *Server) handleOrderList(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	pageN, size, errMsg := parsePage(r)
	if errMsg != "" {
		writeErr(w, http.StatusBadRequest, "bad_request", errMsg)
		return
	}
	orders := s.Store.OrdersOf(u.ID)
	total := len(orders)
	start := (pageN - 1) * size
	if start > total {
		start = total
	}
	end := start + size
	if end > total {
		end = total
	}
	orders = orders[start:end]
	out := make([]any, 0, len(orders))
	for _, o := range orders {
		out = append(out, s.orderWithPayment(o))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"orders": out,
		"page":   map[string]any{"page": pageN, "page_size": size, "total": total},
	})
}

func (s *Server) handleOrderGet(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	o, err := s.Store.OrderByID(r.PathValue("id"))
	if err != nil || o.UserID != u.ID {
		writeErr(w, http.StatusNotFound, "not_found", "order not found")
		return
	}
	writeJSON(w, http.StatusOK, s.orderWithPayment(o))
}

func (s *Server) handleOrderCancel(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	o, err := s.Store.CancelOrder(u.ID, r.PathValue("id"))
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeErr(w, http.StatusConflict, "conflict", "order cannot be cancelled in its current state")
			return
		}
		writeErr(w, http.StatusNotFound, "not_found", "order not found")
		return
	}
	writeJSON(w, http.StatusOK, toOrderView(o))
}

func (s *Server) handleOrderPay(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	o, err := s.Store.OrderByID(r.PathValue("id"))
	if err != nil || o.UserID != u.ID {
		writeErr(w, http.StatusNotFound, "not_found", "order not found")
		return
	}
	// A conflicted order stays unpayable: retry is refused, recreate instead.
	if o.Status == "unpayable" {
		writeStockConflict(w, s.liveDeadLines(o))
		return
	}
	var body struct {
		Provider string `json:"provider"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Provider == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "provider is required")
		return
	}
	pay, err := s.Store.CreatePayment(o.ID, o.TotalMinor, o.Currency, body.Provider)
	if err != nil {
		if errors.Is(err, store.ErrUnpayable) {
			writeStockConflict(w, s.liveDeadLines(o))
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	// Stub provider: immediate success. Stock is decremented atomically
	// inside MarkPaymentSucceeded; losing the race marks the order
	// unpayable and names the dead lines, the payment stays pending so no
	// money moves (cart untouched).
	if err := s.Store.MarkPaymentSucceeded(pay.ID, "stub-"+pay.ID); err != nil {
		var shortage *store.InsufficientStockError
		if errors.As(err, &shortage) {
			writeStockConflict(w, shortage.Items)
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	s.Store.NotePaymentSucceeded(o.ID)
	pay, _ = s.Store.PaymentByID(pay.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"payment": map[string]any{
			"id": pay.ID, "order_id": pay.OrderID, "provider": pay.Provider,
			"status":     pay.Status,
			"amount":     map[string]any{"amount_minor": pay.AmountMinor, "currency": pay.Currency},
			"created_at": pay.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		},
		"payment_url": "https://pay.example/checkout/" + pay.ID,
	})
}

// handleOrderRecreate rebuilds a fresh order from the current cart minus
// the dead lines of an unpayable order. The conflicted order stays
// unpayable; no charge attaches to the failed attempt.
func (s *Server) handleOrderRecreate(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	var body struct {
		Slot string `json:"slot"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
			return
		}
	}
	o, err := s.Store.RecreateOrder(u.ID, r.PathValue("id"), body.Slot)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "not_found", "order not found")
			return
		}
		if errors.Is(err, store.ErrConflict) {
			writeJSON(w, http.StatusConflict, map[string]any{"code": "not_unpayable", "message": "only an unpayable order can be recreated"})
			return
		}
		if errors.Is(err, store.ErrEmptyCart) {
			writeErr(w, 422, "unprocessable", "cart is empty after dropping dead lines")
			return
		}
		if errors.Is(err, store.ErrNoShop) {
			writeJSON(w, 422, map[string]any{"code": "no_shop", "message": "pick a shop before checkout"})
			return
		}
		if errors.Is(err, store.ErrSlotBusy) {
			writeJSON(w, http.StatusConflict, map[string]any{"code": "slot_busy", "message": "slot is busy", "suggested_slot": s.Store.SuggestSlot(body.Slot)})
			return
		}
		var shortage *store.InsufficientStockError
		if errors.As(err, &shortage) {
			writeStockConflict(w, shortage.Items)
			return
		}
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, toOrderView(o))
}

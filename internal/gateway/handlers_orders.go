package gateway

import (
	"errors"
	"net/http"

	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) handleOrderCreate(w http.ResponseWriter, r *http.Request) {
	u, ok := currentUser(s, r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "invalid or expired token")
		return
	}
	var body struct {
		AddressLine string `json:"address_line"`
		Slot        string `json:"slot"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")
		return
	}
	o, err := s.Store.CreateOrderFromCart(u.ID, body.AddressLine, body.Slot)
	if err != nil {
		if errors.Is(err, store.ErrEmptyCart) {
			writeErr(w, 422, "unprocessable", "cart is empty")
			return
		}
		if errors.Is(err, store.ErrSlotBusy) {
			writeJSON(w, http.StatusConflict, map[string]any{"code": "slot_busy", "message": "slot is busy", "suggested_slot": s.Store.SuggestSlot(body.Slot)})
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
	var body struct {
		Provider string `json:"provider"`
	}
	if err := decodeJSON(r, &body); err != nil || body.Provider == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "provider is required")
		return
	}
	pay, err := s.Store.CreatePayment(o.ID, o.TotalMinor, o.Currency, body.Provider)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	// Stub provider: immediate success. Stock is decremented atomically
	// inside MarkPaymentSucceeded; a shortfall maps to 409 and the payment
	// stays pending (cart untouched).
	if err := s.Store.MarkPaymentSucceeded(pay.ID, "stub-"+pay.ID); err != nil {
		if errors.Is(err, store.ErrInsufficientStock) {
			writeErr(w, http.StatusConflict, "conflict", "insufficient stock")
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

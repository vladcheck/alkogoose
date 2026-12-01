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
			out = append(
				out,
				store.StockShortage{
					ProductID: it.ProductID,
					Name:      it.Name,
					Want:      it.Qty,
					Have:      have,
				},
			)
		}
	}

	return out
}

// unpayableDeadLines names the unpayable order's dead lines. When stock
// recovered after the lost race the recompute comes back empty — fall back
// to the order's own lines with live counts so the conflict still names
// what cannot be retried instead of returning empty dead_lines.
func (s *Server) unpayableDeadLines(o store.Order) []store.StockShortage {
	if dead := s.liveDeadLines(o); len(dead) > 0 {
		return dead
	}
	out := make([]store.StockShortage, 0, len(o.Items))
	for _, it := range o.Items {
		out = append(out, store.StockShortage{
			ProductID: it.ProductID, Name: it.Name, Want: it.Qty,
			Have: s.Store.StockOf(it.ProductID, o.ShopID),
		})
	}

	return out
}

// stockConflictBody is the shared stock_conflict payload: dead lines with
// live counts. Webhooks ack it with 200 (providers retry on 4xx/5xx);
// buyer-facing endpoints return it with 409.
func stockConflictBody(dead []store.StockShortage) map[string]any {
	items := make([]any, 0, len(dead))
	for _, d := range dead {
		items = append(items, map[string]any{
			"product_id": d.ProductID, "name": d.Name,
			"want": d.Want, "have": d.Have,
		})
	}

	return map[string]any{
		"code": "stock_conflict", "message": "insufficient stock: first successful payment wins",
		"dead_lines": items,
	}
}

// writeStockConflict names the dead lines: an explicit, actionable error —
// never silent, never charged.
func writeStockConflict(w http.ResponseWriter, dead []store.StockShortage) {
	writeJSON(w, http.StatusConflict, stockConflictBody(dead))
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
	err := decodeJSON(r, &body)
	if err != nil {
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
			writeJSON(
				w,
				422,
				map[string]any{"code": "no_shop", "message": "pick a shop before checkout"},
			)

			return
		}
		if errors.Is(err, store.ErrSlotBusy) {
			writeJSON(
				w,
				http.StatusConflict,
				map[string]any{
					"code":           "slot_busy",
					"message":        "slot is busy",
					"suggested_slot": s.Store.SuggestSlot(body.Slot),
				},
			)

			return
		}
		if shortage, ok := errors.AsType[*store.InsufficientStockError](err); ok {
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
	start = min(start, total)
	end := start + size
	end = min(end, total)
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
			writeErr(
				w,
				http.StatusConflict,
				"conflict",
				"order cannot be cancelled in its current state",
			)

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
		writeStockConflict(w, s.unpayableDeadLines(o))

		return
	}
	var body struct {
		Provider string `json:"provider"`
	}
	err = decodeJSON(r, &body)
	if err != nil || body.Provider == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "provider is required")

		return
	}
	pay, err := s.Store.CreatePayment(o.ID, o.TotalMinor, o.Currency, body.Provider)
	if err != nil {
		writePayCreateErr(w, s, o, err)

		return
	}
	// Stub provider: immediate success. Stock is decremented atomically
	// inside MarkPaymentSucceeded; losing the race marks the order
	// unpayable and names the dead lines, the payment stays pending so no
	// money moves (cart untouched).
	err = s.Store.MarkPaymentSucceeded(pay.ID, "stub-"+pay.ID)
	if err != nil {
		writePaySettleErr(w, s, o, err)

		return
	}
	s.Store.NotePaymentSucceeded(o.ID)
	pay, _ = s.Store.PaymentByID(pay.ID)
	writePaymentView(w, pay)
}

// writePayCreateErr maps the CreatePayment failure to its HTTP response.
func writePayCreateErr(w http.ResponseWriter, s *Server, o store.Order, err error) {
	if errors.Is(err, store.ErrUnpayable) {
		writeStockConflict(w, s.unpayableDeadLines(o))

		return
	}
	writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
}

// writePaySettleErr maps the MarkPaymentSucceeded failure to its HTTP response.
func writePaySettleErr(w http.ResponseWriter, s *Server, o store.Order, err error) {
	if shortage, ok := errors.AsType[*store.InsufficientStockError](err); ok {
		dead := shortage.Items
		if len(dead) == 0 {
			dead = s.unpayableDeadLines(o)
		}
		writeStockConflict(w, dead)

		return
	}
	writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
}

// writePaymentView renders the settled payment with its checkout URL.
func writePaymentView(w http.ResponseWriter, pay store.Payment) {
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
		err := decodeJSON(r, &body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "bad_request", "invalid JSON body")

			return
		}
	}
	o, err := s.Store.RecreateOrder(u.ID, r.PathValue("id"), body.Slot)
	if err == nil {
		writeJSON(w, http.StatusCreated, toOrderView(o))

		return
	}
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "not_found", "order not found")

		return
	}
	s.writeRecreateErr(w, body.Slot, err)
}

// writeRecreateErr maps the remaining RecreateOrder failures to HTTP responses.
func (s *Server) writeRecreateErr(w http.ResponseWriter, slot string, err error) {
	if errors.Is(err, store.ErrConflict) {
		writeJSON(
			w,
			http.StatusConflict,
			map[string]any{
				"code":    "not_unpayable",
				"message": "only an unpayable order can be recreated",
			},
		)

		return
	}
	if errors.Is(err, store.ErrEmptyCart) {
		writeErr(w, 422, "unprocessable", "cart is empty after dropping dead lines")

		return
	}
	if errors.Is(err, store.ErrNoShop) {
		writeJSON(
			w,
			422,
			map[string]any{"code": "no_shop", "message": "pick a shop before checkout"},
		)

		return
	}
	if errors.Is(err, store.ErrSlotBusy) {
		writeJSON(
			w,
			http.StatusConflict,
			map[string]any{
				"code":           "slot_busy",
				"message":        "slot is busy",
				"suggested_slot": s.Store.SuggestSlot(slot),
			},
		)

		return
	}
	if errors.Is(err, store.ErrShopConflict) {
		writeJSON(
			w,
			http.StatusConflict,
			map[string]any{"code": "shop_conflict", "message": err.Error()},
		)

		return
	}
	if shortage, ok := errors.AsType[*store.InsufficientStockError](err); ok {
		writeStockConflict(w, shortage.Items)

		return
	}
	writeErr(w, http.StatusBadRequest, "bad_request", err.Error())
}

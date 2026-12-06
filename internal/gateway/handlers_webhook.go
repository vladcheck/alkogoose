package gateway

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/vladcheck/alkogoose/internal/store"
)

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "cannot read body")

		return
	}
	if !s.checkWebhookSignature(w, r, raw) {
		return
	}
	var body struct {
		Provider string `json:"provider"`
		Payload  struct {
			PaymentID string `json:"payment_id"`
			OrderID   string `json:"order_id"`
			Status    string `json:"status"`
		} `json:"payload"`
		Signature string `json:"signature"`
	}
	err = json.Unmarshal(raw, &body)
	if err != nil || body.Provider == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "provider and payload required")

		return
	}
	paymentID, ok := s.resolveWebhookPayment(w, body.Payload.PaymentID, body.Payload.OrderID)
	if !ok {
		return
	}
	// Only success transitions the order; anything else is acked without change.
	if body.Payload.Status == "" || body.Payload.Status == "succeeded" {
		s.applyWebhookSuccess(w, body.Provider, paymentID)

		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"payment_id": paymentID, "processed": true})
}

// checkWebhookSignature verifies the HMAC signature of the raw payload.
func (s *Server) checkWebhookSignature(w http.ResponseWriter, r *http.Request, raw []byte) bool {
	mac := hmac.New(sha256.New, []byte(s.WebhookSecret))
	mac.Write(raw)
	want := hex.EncodeToString(mac.Sum(nil))
	got := r.Header.Get("X-Signature")
	if s.WebhookSecret == "" || got == "" || !hmac.Equal([]byte(want), []byte(got)) {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "bad webhook signature")

		return false
	}

	return true
}

// resolveWebhookPayment maps the payload to a known payment id.
func (s *Server) resolveWebhookPayment(
	w http.ResponseWriter,
	paymentID, orderID string,
) (string, bool) {
	if paymentID == "" && orderID != "" {
		p, err := s.Store.PaymentByOrder(orderID)
		if err == nil {
			paymentID = p.ID
		}
	}
	if paymentID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "payment_id or order_id required")

		return "", false
	}
	_, err := s.Store.PaymentByID(paymentID)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "unknown payment")

		return "", false
	}

	return paymentID, true
}

// applyWebhookSuccess transitions the order on success and acks the provider.
func (s *Server) applyWebhookSuccess(w http.ResponseWriter, provider, paymentID string) {
	err := s.Store.MarkPaymentSucceeded(paymentID, provider+":"+paymentID)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeJSON(w, http.StatusOK, map[string]any{"payment_id": paymentID, "processed": false})

			return
		}
		if shortage, ok := errors.AsType[*store.InsufficientStockError](err); ok {
			// Providers retry on 4xx/5xx, so ack 200 carrying the
			// stock_conflict body instead of a 409.
			ack := stockConflictBody(s.webhookDeadLines(paymentID, shortage.Items))
			ack["payment_id"] = paymentID
			ack["processed"] = false
			writeJSON(w, http.StatusOK, ack)

			return
		}
	}
	p, err := s.Store.PaymentByID(paymentID)
	if err == nil {
		s.Store.NotePaymentSucceeded(p.OrderID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"payment_id": paymentID, "processed": true})
}

// webhookDeadLines falls back to the order's own lines with live counts when
// the race recompute comes back empty (stock recovered after the conflict),
// so the ack still names what cannot be retried.
func (s *Server) webhookDeadLines(
	paymentID string,
	items []store.StockShortage,
) []store.StockShortage {
	if len(items) > 0 {
		return items
	}
	p, err := s.Store.PaymentByID(paymentID)
	if err != nil {
		return items
	}
	o, err := s.Store.OrderByID(p.OrderID)
	if err != nil {
		return items
	}

	return s.unpayableDeadLines(o)
}

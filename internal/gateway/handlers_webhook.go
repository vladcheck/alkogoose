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
	mac := hmac.New(sha256.New, []byte(s.WebhookSecret))
	mac.Write(raw)
	want := hex.EncodeToString(mac.Sum(nil))
	got := r.Header.Get("X-Signature")
	if s.WebhookSecret == "" || got == "" || !hmac.Equal([]byte(want), []byte(got)) {
		writeErr(w, http.StatusUnauthorized, "unauthorized", "bad webhook signature")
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
	if err := json.Unmarshal(raw, &body); err != nil || body.Provider == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "provider and payload required")
		return
	}
	paymentID := body.Payload.PaymentID
	if paymentID == "" && body.Payload.OrderID != "" {
		if p, err := s.Store.PaymentByOrder(body.Payload.OrderID); err == nil {
			paymentID = p.ID
		}
	}
	if paymentID == "" {
		writeErr(w, http.StatusBadRequest, "bad_request", "payment_id or order_id required")
		return
	}
	if _, err := s.Store.PaymentByID(paymentID); err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", "unknown payment")
		return
	}
	// Only success transitions the order; anything else is acked without change.
	if body.Payload.Status == "" || body.Payload.Status == "succeeded" {
		if err := s.Store.MarkPaymentSucceeded(paymentID, body.Provider+":"+paymentID); err != nil {
			var shortage *store.InsufficientStockError
			if errors.As(err, &shortage) {
				writeStockConflict(w, shortage.Items)
				return
			}
		} else if p, err := s.Store.PaymentByID(paymentID); err == nil {
			s.Store.NotePaymentSucceeded(p.OrderID)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"payment_id": paymentID, "processed": true})
}

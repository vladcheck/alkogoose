package gateway

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vladcheck/alkogoose/internal/events"
)

// Outbox rows are read back through ClaimOutboxBatch (events.OutboxRecord
// per ruling C2); no inline publish exists in scope B.

func claimAllOutbox(t *testing.T, s *Server) []events.OutboxRecord {
	t.Helper()
	rows, err := s.Store.ClaimOutboxBatch(context.Background(), 100)
	if err != nil {
		t.Fatalf("claim outbox: %v", err)
	}

	return rows
}

func outboxByEvent(rows []events.OutboxRecord, event string) []events.OutboxRecord {
	var out []events.OutboxRecord
	for _, r := range rows {
		if r.Event == event {
			out = append(out, r)
		}
	}

	return out
}

func decodeOutboxPayload(t *testing.T, r events.OutboxRecord) events.OrderEvent {
	t.Helper()
	var ev events.OrderEvent
	err := json.Unmarshal(r.Payload, &ev)
	if err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}

	return ev
}

func putCartQty(t *testing.T, s *Server, tok, pid string, qty int) {
	t.Helper()
	rec := doReq(t, s, "PUT", "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": qty}},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("cart code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestOrderCreateWritesOutbox(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "ob-create@x.t")
	pid := firstCatalogID(t, s)
	pickShop(t, s, tok)
	putCartQty(t, s, tok, pid, 2) // W-1 price 1000 x2 = 2000
	rec := doReq(t, s, "POST", "/v1/orders", tok, map[string]string{"slot": "10:00-12:00"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String())
	}
	rows := outboxByEvent(claimAllOutbox(t, s), events.EventOrderCreated)
	if len(rows) != 1 {
		t.Fatalf("created rows=%d, want 1", len(rows))
	}
	ev := decodeOutboxPayload(t, rows[0])
	if ev.Data["v"] != "1" || ev.Data["total_minor"] != "2000" {
		t.Fatalf("data=%v, want v=1 total_minor=2000", ev.Data)
	}
	if ev.Data["shop_id"] == "" || ev.Data["slot"] != "10:00-12:00" {
		t.Fatalf("data=%v, want shop_id set and slot kept", ev.Data)
	}
}

func TestOrderPayWritesOutbox(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "ob-pay@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	if rec := doReq(
		t,
		s,
		"POST",
		"/v1/orders/"+oid+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	rows := outboxByEvent(claimAllOutbox(t, s), events.EventOrderPaid)
	if len(rows) != 1 {
		t.Fatalf("paid rows=%d, want 1", len(rows))
	}
	ev := decodeOutboxPayload(t, rows[0])
	if ev.OrderID != oid {
		t.Fatalf("order_id=%q, want %q", ev.OrderID, oid)
	}
	if ev.Data["v"] != "1" || ev.Data["total_minor"] == "" || ev.Data["payment_id"] == "" {
		t.Fatalf("data=%v, want v/total_minor/payment_id", ev.Data)
	}
}

func TestOrderCancelWritesOutbox(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "ob-cancel@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	if rec := doReq(
		t,
		s,
		"POST",
		"/v1/orders/"+oid+"/cancel",
		tok,
		nil,
	); rec.Code != http.StatusOK {
		t.Fatalf("cancel code=%d body=%s", rec.Code, rec.Body.String())
	}
	rows := outboxByEvent(claimAllOutbox(t, s), events.EventOrderCancelled)
	if len(rows) != 1 {
		t.Fatalf("cancelled rows=%d, want 1", len(rows))
	}
	ev := decodeOutboxPayload(t, rows[0])
	if ev.OrderID != oid || ev.Data["v"] != "1" {
		t.Fatalf("ev=%+v, want order_id match and v=1", ev)
	}
}

func TestOrderRecreateWritesOutboxWithPrevID(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	p1, p2 := firstTwoCatalogIDs(t, s)
	tokU, _ := registerToken(t, s, "obRecU@x.t")
	tokW, _ := registerToken(t, s, "obRecW@x.t")
	tokD, _ := registerToken(t, s, "obRecD@x.t")
	shop := pickShop(t, s, tokU)
	for _, tok := range []string{tokW, tokD} {
		if rec := doReq(
			t,
			s,
			"PUT",
			"/v1/cart/shop",
			tok,
			map[string]string{"shop_id": shop},
		); rec.Code != http.StatusOK {
			t.Fatalf("pick code=%d", rec.Code)
		}
	}
	have2 := s.Store.StockOf(p2, shop)
	if rec := doReq(t, s, "PUT", "/v1/cart", tokD, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": have2 - 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("D write code=%d body=%s", rec.Code, rec.Body.String())
	}
	oidD := createOrder(t, s, tokD)
	if rec := doReq(
		t,
		s,
		"POST",
		"/v1/orders/"+oidD+"/pay",
		tokD,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("D pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(t, s, "PUT", "/v1/cart", tokU, map[string]any{
		"items": []any{
			map[string]any{"product_id": p1, "qty": 1},
			map[string]any{"product_id": p2, "qty": 1},
		},
	}); rec.Code != http.StatusOK {
		t.Fatalf("U write code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec := doReq(t, s, "POST", "/v1/orders", tokU, map[string]string{"slot": "12:00-14:00"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("U create code=%d body=%s", rec.Code, rec.Body.String())
	}
	var o struct {
		ID string `json:"id"`
	}
	decodeBody(t, rec.Body.Bytes(), &o)
	if rec := doReq(t, s, "PUT", "/v1/cart", tokW, map[string]any{
		"items": []any{map[string]any{"product_id": p2, "qty": 1}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("W write code=%d body=%s", rec.Code, rec.Body.String())
	}
	oidW := createOrder(t, s, tokW)
	if rec := doReq(
		t,
		s,
		"POST",
		"/v1/orders/"+oidW+"/pay",
		tokW,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("W pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doReq(
		t,
		s,
		"POST",
		"/v1/orders/"+o.ID+"/pay",
		tokU,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusConflict {
		t.Fatalf("U pay code=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
	rec = doReq(t, s, "POST", "/v1/orders/"+o.ID+"/recreate", tokU, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("recreate code=%d body=%s", rec.Code, rec.Body.String())
	}
	var nu struct {
		ID string `json:"id"`
	}
	decodeBody(t, rec.Body.Bytes(), &nu)
	rows := outboxByEvent(claimAllOutbox(t, s), events.EventOrderCreated)
	var recreated *events.OutboxRecord
	for i := range rows {
		if rows[i].OrderID == nu.ID {
			recreated = &rows[i]
		}
	}
	if recreated == nil {
		t.Fatalf("no created row for recreated order %s in %+v", nu.ID, rows)
	}
	ev := decodeOutboxPayload(t, *recreated)
	if ev.Data["prev_order_id"] != o.ID {
		t.Fatalf("data=%v, want prev_order_id=%s", ev.Data, o.ID)
	}
}

func TestWebhookSuccessWritesOutbox(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "ob-wh@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	o, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	pay, err := s.Store.CreatePayment(oid, o.TotalMinor, o.Currency, "stub")
	if err != nil {
		t.Fatal(err)
	}
	body := map[string]any{
		"provider": "stub",
		"payload":  map[string]any{"payment_id": pay.ID, "status": "succeeded"},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal webhook body: %v", err)
	}
	mac := hmac.New(sha256.New, []byte("whsecret"))
	mac.Write(raw)
	req := httptest.NewRequestWithContext(context.Background(),
		http.MethodPost, "/v1/webhooks/payment", bytes.NewReader(raw))
	req.Header.Set("X-Signature", hex.EncodeToString(mac.Sum(nil)))
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("webhook code=%d body=%s", rec.Code, rec.Body.String())
	}
	rows := outboxByEvent(claimAllOutbox(t, s), events.EventOrderPaid)
	if len(rows) != 1 {
		t.Fatalf("paid rows=%d, want 1", len(rows))
	}
	ev := decodeOutboxPayload(t, rows[0])
	if ev.OrderID != oid || ev.Data["payment_id"] != pay.ID || ev.Data["provider"] != "stub" {
		t.Fatalf("ev=%+v, want order/payment/provider match", ev)
	}
}

func TestStoreFailureWritesNoOutbox(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "ob-empty@x.t")
	rec := doReq(t, s, "POST", "/v1/orders", tok, map[string]string{"slot": ""})
	if rec.Code != 422 {
		t.Fatalf("code=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	if rows := claimAllOutbox(t, s); len(rows) != 0 {
		t.Fatalf("outbox rows=%d, want 0 on refused write", len(rows))
	}
}

func TestDoublePayOutboxBounded(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "ob-dbl@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	for i := range 2 {
		if rec := doReq(
			t,
			s,
			"POST",
			"/v1/orders/"+oid+"/pay",
			tok,
			map[string]string{"provider": "stub"},
		); rec.Code != http.StatusOK {
			t.Fatalf("pay %d code=%d body=%s", i, rec.Code, rec.Body.String())
		}
	}
	rows := outboxByEvent(claimAllOutbox(t, s), events.EventOrderPaid)
	if len(rows) > 2 {
		t.Fatalf("paid rows=%d, want at most 2 (idempotent retry)", len(rows))
	}
}

package gateway

import (
	"encoding/json"
	"net/http"
	"testing"
)

func stockOf(t *testing.T, s *Server, pid, shop string) int {
	t.Helper()

	return s.Store.StockOf(pid, shop)
}

func TestPayDecrementsStockExactly(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "stockok@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	o, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	if o.ShopID == "" {
		t.Fatal("order must carry a shop_id")
	}
	before := stockOf(t, s, pid, o.ShopID)
	if before < 1 {
		t.Fatalf("setup: stock = %d, want >= 1", before)
	}
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oid+"/pay",
		tok,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("pay code=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := stockOf(t, s, pid, o.ShopID); got != before-1 {
		t.Fatalf("stock after pay = %d, want %d", got, before-1)
	}
	// Order view exposes the fulfilling shop.
	get := doReq(t, s, http.MethodGet, "/v1/orders/"+oid, tok, nil)
	var gv struct {
		ShopID string `json:"shop_id"`
	}
	if err := json.Unmarshal(get.Body.Bytes(), &gv); err != nil {
		t.Fatal(err)
	}
	if gv.ShopID != o.ShopID {
		t.Fatalf("view shop_id=%q, want %q", gv.ShopID, o.ShopID)
	}
}

func TestPayInsufficientStock409(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "stock409@x.t")
	pid := firstCatalogID(t, s)
	shop := pickShop(t, s, tok)
	// More than the picked shop holds (seed rule caps at 12): the write
	// is rejected with 409 naming the dead line and live count.
	rec := doReq(t, s, http.MethodPut, "/v1/cart", tok, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": 100}},
	})
	if rec.Code != http.StatusConflict {
		t.Fatalf("cart code=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
	var conflict struct {
		Code      string `json:"code"`
		DeadLines []struct {
			ProductID string `json:"product_id"`
			Name      string `json:"name"`
			Want      int    `json:"want"`
			Have      int    `json:"have"`
		} `json:"dead_lines"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.Code != "stock_conflict" {
		t.Fatalf("code=%q, want stock_conflict", conflict.Code)
	}
	if len(conflict.DeadLines) != 1 || conflict.DeadLines[0].ProductID != pid {
		t.Fatalf("dead_lines=%+v, want the over-qty line", conflict.DeadLines)
	}
	if want := stockOf(
		t,
		s,
		pid,
		shop,
	); conflict.DeadLines[0].Have != want ||
		conflict.DeadLines[0].Want != 100 {
		t.Fatalf("dead line=%+v, want want=100 have=%d", conflict.DeadLines[0], want)
	}
	// The refused write persists nothing.
	cart := doReq(t, s, http.MethodGet, "/v1/cart", tok, nil)
	var cv struct {
		Items []any `json:"items"`
	}
	if err := json.Unmarshal(cart.Body.Bytes(), &cv); err != nil {
		t.Fatal(err)
	}
	if len(cv.Items) != 0 {
		t.Fatalf("refused cart write must persist nothing, body=%s", cart.Body.String())
	}
}

func TestPayLostRaceNamesDeadLines(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tokA, _ := registerToken(t, s, "racerA@x.t")
	tokB, _ := registerToken(t, s, "racerB@x.t")
	pid := firstCatalogID(t, s)
	shopA := pickShop(t, s, tokA)
	// Both buyers pick the same shop so they contest the same units.
	rec := doReq(t, s, http.MethodPut, "/v1/cart/shop", tokB, map[string]string{"shop_id": shopA})
	if rec.Code != http.StatusOK {
		t.Fatalf("pick shop code=%d body=%s", rec.Code, rec.Body.String())
	}
	have := stockOf(t, s, pid, shopA)
	if have < 2 {
		t.Fatalf("setup: stock = %d, want >= 2", have)
	}
	// A takes everything, B takes one: both writes fit at write time.
	if rec := doReq(t, s, http.MethodPut, "/v1/cart", tokA, map[string]any{
		"items": []any{map[string]any{"product_id": pid, "qty": have}},
	}); rec.Code != http.StatusOK {
		t.Fatalf("cart A code=%d body=%s", rec.Code, rec.Body.String())
	}
	putCart(t, s, tokB, pid)
	oidA := createOrder(t, s, tokA)
	oidB := createOrder(t, s, tokB)
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidA+"/pay",
		tokA,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusOK {
		t.Fatalf("pay A code=%d body=%s", rec.Code, rec.Body.String())
	}
	// B loses the race: 409 names the dead line, B's order is unpayable,
	// B's payment stays pending so no money moves, stock is A's alone.
	payRec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidB+"/pay",
		tokB,
		map[string]string{"provider": "stub"},
	)
	if payRec.Code != http.StatusConflict {
		t.Fatalf("pay B code=%d body=%s, want 409", payRec.Code, payRec.Body.String())
	}
	var conflict struct {
		Code      string `json:"code"`
		DeadLines []struct {
			ProductID string `json:"product_id"`
			Name      string `json:"name"`
			Want      int    `json:"want"`
			Have      int    `json:"have"`
		} `json:"dead_lines"`
	}
	if err := json.Unmarshal(payRec.Body.Bytes(), &conflict); err != nil {
		t.Fatal(err)
	}
	if conflict.Code != "stock_conflict" {
		t.Fatalf("code=%q, want stock_conflict", conflict.Code)
	}
	if len(conflict.DeadLines) != 1 || conflict.DeadLines[0].ProductID != pid ||
		conflict.DeadLines[0].Name == "" {
		t.Fatalf("dead_lines=%+v, want the lost line by name", conflict.DeadLines)
	}
	got, err := s.Store.OrderByID(oidB)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "unpayable" {
		t.Fatalf("loser status=%q, want unpayable", got.Status)
	}
	pay, err := s.Store.PaymentByOrder(oidB)
	if err != nil {
		t.Fatal(err)
	}
	if pay.Status != "pending" {
		t.Fatalf("loser payment status=%q, want pending (no money moves)", pay.Status)
	}
	if q := stockOf(t, s, pid, shopA); q != 0 {
		t.Fatalf("stock = %d, want 0 (winner took all)", q)
	}
	// Retry is refused with the same conflict.
	if rec := doReq(
		t,
		s,
		http.MethodPost,
		"/v1/orders/"+oidB+"/pay",
		tokB,
		map[string]string{"provider": "stub"},
	); rec.Code != http.StatusConflict {
		t.Fatalf("retry code=%d body=%s, want 409", rec.Code, rec.Body.String())
	}
}

// Finding 4: retrying an unpayable order after stock recovered must still
// name the order's lines with live counts, never an empty dead_lines. (No
// restock API exists, so the recovered state is exercised at the helper
// level: with intact stock the recompute is empty and the fallback kicks
// in; the pay path serves unpayableDeadLines in all three branches.)
func TestUnpayableRetryAfterRecoveryNamesLines(t *testing.T) {
	t.Parallel()
	s := newTestServer()
	tok, _ := registerToken(t, s, "recover@x.t")
	pid := firstCatalogID(t, s)
	putCart(t, s, tok, pid)
	oid := createOrder(t, s, tok)
	o, err := s.Store.OrderByID(oid)
	if err != nil {
		t.Fatal(err)
	}
	// Stock intact: the recompute is empty, so the fallback names the
	// order's own lines with live counts.
	if dead := s.liveDeadLines(o); len(dead) != 0 {
		t.Fatalf("setup: liveDeadLines = %+v, want empty with intact stock", dead)
	}
	fallback := s.unpayableDeadLines(o)
	if len(fallback) != len(o.Items) || len(fallback) == 0 {
		t.Fatalf("unpayableDeadLines = %+v, want all %d order lines", fallback, len(o.Items))
	}
	for i, d := range fallback {
		want := s.Store.StockOf(o.Items[i].ProductID, o.ShopID)
		if d.ProductID != o.Items[i].ProductID || d.Want != o.Items[i].Qty || d.Have != want {
			t.Fatalf("fallback line %d = %+v, want product %s want %d have %d",
				i, d, o.Items[i].ProductID, o.Items[i].Qty, want)
		}
	}
}

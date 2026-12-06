package store

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/vladcheck/alkogoose/internal/events"
)

// SuggestSlot returns the next slot after busy, wrapping around.
func (p *Postgres) SuggestSlot(busy string) string {
	for i, s := range Slots {
		if s == busy {
			return Slots[(i+1)%len(Slots)]
		}
	}

	return Slots[0]
}

// NotePaymentSucceeded clears the buyer's cart lines but keeps the picked
// shop (like Memory and ClearCart): the next order starts at the same shop.
func (p *Postgres) NotePaymentSucceeded(orderID string) {
	ctx := pgCtx()
	var userID string
	err := p.pool.QueryRow(ctx, `SELECT user_id::text FROM orders WHERE id=$1::uuid`, uuidOrNil(orderID)).
		Scan(&userID)
	if err != nil {
		return
	}
	// Best-effort cleanup.
	_, _ = p.pool.Exec(ctx, `DELETE FROM cart_items WHERE cart_user_id=$1::uuid`, uuidOrNil(userID))
}

func (p *Postgres) CreateOrderFromCart(userID, slot string) (Order, error) {
	ctx := pgCtx()
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	o, err := p.createOrderTx(ctx, tx, userID, slot, nil)
	if err != nil {
		return Order{}, err
	}
	raw, err := outboxEventPayload(o.ID, events.EventOrderCreated, map[string]string{
		"total_minor": strconv.FormatInt(o.TotalMinor, 10),
		"shop_id":     o.ShopID,
		"slot":        o.Slot,
	})
	if err != nil {
		return Order{}, err
	}
	err = insertOutboxTx(ctx, tx, o.ID, events.EventOrderCreated, raw)
	if err != nil {
		return Order{}, err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return Order{}, err
	}

	return o, nil
}

// RecreateOrder builds a fresh order from the current cart minus the dead
// lines of an unpayable order; the conflicted order stays unpayable.
func (p *Postgres) RecreateOrder(userID, orderID, slot string) (Order, error) {
	ctx := pgCtx()
	o, err := p.scanOrder(ctx, orderID)
	if err != nil {
		return Order{}, err
	}
	if o.UserID != userID {
		return Order{}, ErrNotFound
	}
	if o.Status != orderStatusUnpayable {
		return Order{}, ErrConflict
	}
	// The fresh order rebuilds at the original order's shop: a cart picked
	// to another shop would mix shops, so reject and name the conflict
	// instead of silently re-pointing the cart.
	if cs := p.CartShopOf(userID); cs != "" && cs != o.ShopID {
		return Order{}, fmt.Errorf(
			"%w: cart picked to shop %s, order is at shop %s",
			ErrShopConflict,
			cs,
			o.ShopID,
		)
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	dead, err := loadRecreateDeadLinesTx(ctx, tx, orderID, o.ShopID)
	if err != nil {
		return Order{}, err
	}
	if slot == "" {
		slot = o.Slot
	}
	nu, err := p.createOrderTx(ctx, tx, userID, slot, dead)
	if err != nil {
		return Order{}, err
	}
	err = insertRecreatedOutboxTx(ctx, tx, nu, orderID)
	if err != nil {
		return Order{}, err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return Order{}, err
	}

	return nu, nil
}

// loadRecreateDeadLinesTx names the order's lines that are short at its shop.
func loadRecreateDeadLinesTx(ctx context.Context, tx pgx.Tx, orderID, shopID string,
) (map[string]bool, error) {
	dead := map[string]bool{}
	rows, err := tx.Query(ctx,
		`SELECT oi.product_id::text, oi.qty, COALESCE(ps.qty,0)
		 FROM order_items oi LEFT JOIN product_stock ps
		   ON ps.product_id=oi.product_id AND ps.shop_id=$2::uuid
		 WHERE oi.order_id=$1::uuid`, uuidOrNil(orderID), uuidOrNil(shopID))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pid string
		var qty, have int
		scanErr := rows.Scan(&pid, &qty, &have)
		if scanErr != nil {
			return nil, scanErr
		}
		if have < qty {
			dead[pid] = true
		}
	}

	return dead, nil
}

type cartOrderLine struct {
	productID string
	qty       int
	name      string
	price     int64
}

// createOrderTx snapshots the cart at its picked shop into an order whose
// address line is the shop's address snapshot. Dead product ids (lost-race
// leftovers) and out-of-stock lines are silently dropped, then an emptied
// cart → ErrEmptyCart and remaining shortfalls → *InsufficientStockError.
// Nothing is written on refusal.
func (p *Postgres) createOrderTx(
	ctx context.Context,
	tx pgx.Tx,
	userID, slot string,
	dead map[string]bool,
) (Order, error) {
	raw, err := loadCartOrderLinesTx(ctx, tx, userID)
	if err != nil {
		return Order{}, err
	}
	shopID, shopAddr, err := loadOrderShopTx(ctx, tx, userID, raw)
	if err != nil {
		return Order{}, err
	}
	stock, err := loadShopStockTx(ctx, tx, shopID)
	if err != nil {
		return Order{}, err
	}
	lines := dropDeadOrderLines(raw, stock, dead)
	if len(lines) == 0 {
		return Order{}, ErrEmptyCart
	}
	err = checkSlotBusyTx(ctx, tx, slot, shopID)
	if err != nil {
		return Order{}, err
	}
	short := collectOrderShortages(lines, stock)
	if len(short) > 0 {
		return Order{}, &InsufficientStockError{Items: short}
	}
	o := assembleCartOrder(userID, shopID, shopAddr, slot, lines)
	err = insertCartOrderTx(ctx, tx, userID, shopAddr, slot, o)
	if err != nil {
		return Order{}, err
	}

	return o, nil
}

// loadCartOrderLinesTx reads the cart's product lines in product_id order.
func loadCartOrderLinesTx(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
) ([]cartOrderLine, error) {
	rows, err := tx.Query(ctx,
		// No product-delete endpoint exists: ghost cart lines (if any) are
		// silently dropped by this JOIN, while Memory returns ErrNotFound
		// (see createOrderLocked) — kept in sync by convention.
		`SELECT ci.product_id::text, ci.qty, pr.name, pr.price_minor
		 FROM cart_items ci JOIN products pr ON pr.id=ci.product_id
		 WHERE ci.cart_user_id=$1::uuid ORDER BY ci.product_id`, uuidOrNil(userID))
	if err != nil {
		return nil, err
	}
	var raw []cartOrderLine
	for rows.Next() {
		var l cartOrderLine
		err := rows.Scan(&l.productID, &l.qty, &l.name, &l.price)
		if err != nil {
			rows.Close()

			return nil, err
		}
		raw = append(raw, l)
	}
	rows.Close()

	return raw, nil
}

// loadOrderShopTx resolves the cart's picked shop and its address snapshot.
func loadOrderShopTx(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
	raw []cartOrderLine,
) (string, string, error) {
	var shopID, shopAddr string
	err := tx.QueryRow(ctx, `SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`, uuidOrNil(userID)).
		Scan(&shopID)
	if err != nil {
		return "", "", err
	}
	if shopID == "" {
		return "", "", ErrNoShop
	}
	var pids []string
	for _, l := range raw {
		pids = append(pids, l.productID)
	}
	err = ensureShopsAndStock(ctx, tx, pids)
	if err != nil {
		return "", "", err
	}
	err = tx.QueryRow(ctx, `SELECT address_line FROM shops WHERE id=$1::uuid`, uuidOrNil(shopID)).
		Scan(&shopAddr)
	if err != nil {
		return "", "", ErrNoShop
	}

	return shopID, shopAddr, nil
}

// loadShopStockTx maps every product id to its live qty at the shop.
func loadShopStockTx(
	ctx context.Context,
	tx pgx.Tx,
	shopID string,
) (map[string]int, error) {
	stock := map[string]int{}
	srows, err := tx.Query(
		ctx,
		`SELECT ps.product_id::text, CASE WHEN pr.in_stock THEN ps.qty ELSE 0 END FROM product_stock ps JOIN products pr ON pr.id=ps.product_id WHERE ps.shop_id=$1::uuid FOR SHARE OF pr`,
		uuidOrNil(shopID),
	)
	if err != nil {
		return nil, err
	}
	for srows.Next() {
		var pid string
		var qty int
		err := srows.Scan(&pid, &qty)
		if err != nil {
			srows.Close()

			return nil, err
		}
		stock[pid] = qty
	}
	srows.Close()

	return stock, nil
}

// dropDeadOrderLines removes lost-race and out-of-stock lines.
func dropDeadOrderLines(
	raw []cartOrderLine,
	stock map[string]int,
	dead map[string]bool,
) []cartOrderLine {
	var lines []cartOrderLine
	for _, l := range raw {
		if dead[l.productID] {
			continue
		}
		if stock[l.productID] <= 0 {
			continue
		}
		lines = append(lines, l)
	}

	return lines
}

// checkSlotBusyTx refuses an already-booked pickup window at the same shop.
func checkSlotBusyTx(ctx context.Context, tx pgx.Tx, slot, shopID string) error {
	if slot == "" {
		return nil
	}
	var busy bool
	// Pickup windows are per-shop capacity (each shop fulfills its own
	// orders), so only the same shop blocks the slot.
	err := tx.QueryRow(
		ctx,
		`SELECT exists(SELECT 1 FROM orders WHERE slot=$1 AND shop_id=$2::uuid AND status NOT IN ('cancelled','delivered','unpayable'))`,
		slot,
		uuidOrNil(shopID),
	).Scan(&busy)
	if err != nil {
		return err
	}
	if busy {
		return ErrSlotBusy
	}

	return nil
}

// collectOrderShortages names the lines exceeding live shop stock.
func collectOrderShortages(lines []cartOrderLine, stock map[string]int) []StockShortage {
	var short []StockShortage
	for _, l := range lines {
		if have := stock[l.productID]; l.qty > have {
			short = append(
				short,
				StockShortage{ProductID: l.productID, Name: l.name, Want: l.qty, Have: have},
			)
		}
	}

	return short
}

// assembleCartOrder totals the kept lines into a created order.
func assembleCartOrder(
	userID, shopID, shopAddr, slot string,
	lines []cartOrderLine,
) Order {
	o := Order{
		ID: uuid.NewString(), UserID: userID, Status: orderStatusCreated, ShopID: shopID,
		Items: nil, TotalMinor: 0,
		AddressLine: shopAddr, Slot: slot, Currency: defaultCurrency, CreatedAt: time.Now().UTC(),
	}
	for _, l := range lines {
		o.Items = append(
			o.Items,
			OrderItem{ProductID: l.productID, Name: l.name, Qty: l.qty, PriceMinor: l.price},
		)
		o.TotalMinor += int64(l.qty) * l.price
	}

	return o
}

// insertCartOrderTx persists the order header and its lines.
func insertCartOrderTx(
	ctx context.Context,
	tx pgx.Tx,
	userID, shopAddr, slot string,
	o Order,
) error {
	_, err := tx.Exec(
		ctx,
		`INSERT INTO orders(id,user_id,status,shop_id,address_line,slot,total_minor,currency,created_at)
		 VALUES($1::uuid,$2,'created',$3::uuid,$4,$5,$6,'RUB',$7)`,
		o.ID,
		uuidOrNil(userID),
		uuidOrNil(o.ShopID),
		shopAddr,
		slot,
		o.TotalMinor,
		o.CreatedAt,
	)
	if err != nil {
		if pgFK(err) {
			return ErrNotFound
		}

		return err
	}
	for _, it := range o.Items {
		_, err := tx.Exec(ctx,
			`INSERT INTO order_items(order_id,product_id,name,qty,unit_price_minor)
			 VALUES($1::uuid,$2::uuid,$3,$4,$5)`,
			o.ID, uuidOrNil(it.ProductID), it.Name, it.Qty, it.PriceMinor)
		if err != nil {
			return err
		}
	}

	return nil
}

func (p *Postgres) scanOrder(ctx context.Context, orderID string) (Order, error) {
	var o Order
	err := p.pool.QueryRow(ctx,
		`SELECT id::text,user_id::text,status,COALESCE(shop_id::text,''),address_line,slot,total_minor,currency,created_at
		 FROM orders WHERE id=$1::uuid`, uuidOrNil(orderID)).
		Scan(
			&o.ID, &o.UserID, &o.Status, &o.ShopID, &o.AddressLine, &o.Slot, &o.TotalMinor, &o.Currency, &o.CreatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}

		return Order{}, err
	}
	rows, err := p.pool.Query(
		ctx,
		`SELECT product_id::text,name,qty,unit_price_minor FROM order_items WHERE order_id=$1::uuid ORDER BY product_id`,
		uuidOrNil(orderID),
	)
	if err != nil {
		return Order{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var it OrderItem
		err := rows.Scan(&it.ProductID, &it.Name, &it.Qty, &it.PriceMinor)
		if err != nil {
			return Order{}, err
		}
		o.Items = append(o.Items, it)
	}

	return o, nil
}

// OrdersOf lists a user's orders oldest-first.
func (p *Postgres) OrdersOf(userID string) []Order {
	ctx := pgCtx()
	rows, err := p.pool.Query(
		ctx,
		`SELECT id::text FROM orders WHERE user_id=$1::uuid ORDER BY created_at,id`,
		uuidOrNil(userID),
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		err := rows.Scan(&id)
		if err != nil {
			return nil
		}
		ids = append(ids, id)
	}
	rows.Close()
	var out []Order
	for _, id := range ids {
		o, err := p.scanOrder(ctx, id)
		if err == nil {
			out = append(out, o)
		}
	}

	return out
}

// OrderByID fetches one order with items.
func (p *Postgres) OrderByID(id string) (Order, error) {
	return p.scanOrder(pgCtx(), id)
}

// SetOrderStatus serializes administrative transitions with payment updates.
func (p *Postgres) SetOrderStatus(id, status string) (Order, error) {
	ctx := pgCtx()
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var paymentStatus string
	err = tx.QueryRow(ctx, `SELECT status FROM payments WHERE order_id=$1::uuid FOR UPDATE`, uuidOrNil(id)).
		Scan(&paymentStatus)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Order{}, err
	}
	var current string
	err = tx.QueryRow(ctx, `SELECT status FROM orders WHERE id=$1::uuid FOR UPDATE`, uuidOrNil(id)).
		Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, err
	}
	if paymentStatus != paymentStatusSucceeded || !validAdminOrderTransition(current, status) {
		return Order{}, ErrConflict
	}
	_, err = tx.Exec(ctx, `UPDATE orders SET status=$2 WHERE id=$1::uuid`, uuidOrNil(id), status)
	if err != nil {
		return Order{}, err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return Order{}, err
	}

	return p.OrderByID(id)
}

// CancelOrder cancels unless already paid/delivering/delivered; strangers get ErrNotFound.
func (p *Postgres) CancelOrder(userID, id string) (Order, error) {
	ctx := pgCtx()
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var owner, status string
	err = tx.QueryRow(ctx, `SELECT user_id::text,status FROM orders WHERE id=$1::uuid FOR UPDATE`, uuidOrNil(id)).
		Scan(&owner, &status)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Order{}, ErrNotFound
		}

		return Order{}, err
	}
	if owner != userID {
		return Order{}, ErrNotFound
	}
	switch status {
	case orderStatusCancelled:
		err = tx.Commit(ctx)
		if err != nil {
			return Order{}, err
		}

		return p.OrderByID(id)
	case orderStatusPaid, orderStatusDelivering, orderStatusDelivered:
		return Order{}, ErrConflict
	}
	_, err = tx.Exec(
		ctx,
		`UPDATE orders SET status='cancelled' WHERE id=$1::uuid`,
		uuidOrNil(id),
	)
	if err != nil {
		return Order{}, err
	}
	raw, err := outboxEventPayload(id, events.EventOrderCancelled, nil)
	if err != nil {
		return Order{}, err
	}
	err = insertOutboxTx(ctx, tx, id, events.EventOrderCancelled, raw)
	if err != nil {
		return Order{}, err
	}
	err = tx.Commit(ctx)
	if err != nil {
		return Order{}, err
	}

	return p.OrderByID(id)
}

// stockNeed is one order line with its live cell quantity to decrement.
type stockNeed struct {
	productID string
	qty       int
	name      string
}

// shortLinesTx locks the shop's stock cells in fixed product order and
// names the order lines the shop cannot fulfill right now.
//
//nolint:funlen // Linear lock-check-collect sequence for one order.
func shortLinesTx(
	ctx context.Context,
	tx pgx.Tx,
	orderID, shopID string,
) ([]stockNeed, []StockShortage, error) {
	var (
		needs []stockNeed
		short []StockShortage
		err   error
	)

	rows, err := tx.Query(
		ctx,
		`SELECT product_id::text, qty, name FROM order_items WHERE order_id=$1::uuid ORDER BY product_id`,
		uuidOrNil(orderID),
	)
	if err != nil {
		return nil, nil, err
	}
	for rows.Next() {
		var n stockNeed
		err := rows.Scan(&n.productID, &n.qty, &n.name)
		if err != nil {
			rows.Close()

			return nil, nil, err
		}
		needs = append(needs, n)
	}
	rows.Close()
	for _, n := range needs {
		var active bool
		err := tx.QueryRow(ctx, `SELECT in_stock FROM products WHERE id=$1::uuid FOR SHARE`, uuidOrNil(n.productID)).
			Scan(&active)
		if err != nil {
			return nil, nil, err
		}
		var have int
		err = tx.QueryRow(
			ctx,
			`SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid FOR UPDATE`,
			uuidOrNil(n.productID),
			uuidOrNil(shopID),
		).Scan(&have)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				short = append(
					short,
					StockShortage{ProductID: n.productID, Name: n.name, Want: n.qty, Have: 0},
				)

				continue
			}

			return nil, nil, err
		}
		if !active {
			have = 0
		}
		if have < n.qty {
			short = append(
				short,
				StockShortage{ProductID: n.productID, Name: n.name, Want: n.qty, Have: have},
			)
		}
	}

	return needs, short, nil
}

package store

import (
	"context"
	"log/slog"
	"slices"

	"github.com/jackc/pgx/v5"
)

// ReplaceCart validates every line (unknown product → ErrNotFound, qty < 1 →
// ErrConflict, per-line product check first like Memory), rejects qty above
// the picked shop's live stock, then swaps the cart.
func (p *Postgres) ReplaceCart(userID string, lines []CartLine) error {
	ctx := pgCtx()
	err := p.validateCartLines(ctx, lines)
	if err != nil {
		return err
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(
		ctx,
		`INSERT INTO carts(user_id) VALUES($1::uuid) ON CONFLICT(user_id) DO UPDATE SET updated_at=now()`,
		uuidOrNil(userID),
	)
	if err != nil {
		if pgFK(err) {
			return ErrNotFound
		}

		return err
	}
	var shopID string
	err = tx.QueryRow(ctx, `SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`, uuidOrNil(userID)).
		Scan(&shopID)
	if err != nil {
		return err
	}
	err = checkCartStockTx(ctx, tx, shopID, lines)
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		ctx,
		`DELETE FROM cart_items WHERE cart_user_id=$1::uuid`,
		uuidOrNil(userID),
	)
	if err != nil {
		return err
	}
	for _, l := range lines {
		err = insertCartLineTx(ctx, tx, userID, l)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// validateCartLines rejects unknown products and non-positive quantities.
func (p *Postgres) validateCartLines(ctx context.Context, lines []CartLine) error {
	for _, l := range lines {
		if !p.productExists(ctx, l.ProductID) {
			return ErrNotFound
		}
		if l.Qty < 1 {
			return ErrConflict
		}
	}

	return nil
}

// checkCartStockTx rejects quantities above the picked shop's live stock.
func checkCartStockTx(ctx context.Context, tx pgx.Tx, shopID string, lines []CartLine) error {
	pids := make([]string, 0, len(lines))
	for _, l := range lines {
		pids = append(pids, l.ProductID)
	}
	err := ensureShopsAndStock(ctx, tx, pids)
	if err != nil {
		return err
	}
	var short []StockShortage
	for _, l := range lines {
		var name string
		var have int
		err := tx.QueryRow(
			ctx,
			`SELECT pr.name, CASE WHEN NOT pr.in_stock THEN 0 WHEN $2::uuid IS NULL THEN $3 ELSE COALESCE((SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid),0) END
				 FROM products pr WHERE pr.id=$1::uuid`,
			uuidOrNil(l.ProductID),
			uuidOrNil(shopID),
			l.Qty,
		).Scan(&name, &have)
		if err != nil {
			return err
		}
		if l.Qty > have {
			short = append(
				short,
				StockShortage{ProductID: l.ProductID, Name: name, Want: l.Qty, Have: have},
			)
		}
	}
	if len(short) > 0 {
		return &InsufficientStockError{Items: short}
	}

	return nil
}

// insertCartLineTx persists one validated cart line with its live price.
func insertCartLineTx(ctx context.Context, tx pgx.Tx, userID string, l CartLine) error {
	var price int64
	err := tx.QueryRow(ctx, `SELECT price_minor FROM products WHERE id=$1::uuid`, uuidOrNil(l.ProductID)).
		Scan(&price)
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		ctx,
		`INSERT INTO cart_items(cart_user_id,product_id,qty,unit_price_minor) VALUES($1::uuid,$2::uuid,$3,$4)`,
		uuidOrNil(userID),
		uuidOrNil(l.ProductID),
		l.Qty,
		price,
	)

	return err
}

// CartShopOf returns the cart's picked shop id ("" when none picked).
//
// Contract: best-effort read — a missing cart row or any query failure
// reports "" (no shop). Callers must not infer store health from it;
// write paths (ReplaceCart, SetCartShop) propagate unexpected store
// errors instead, and the gateway maps those to 5xx.
func (p *Postgres) CartShopOf(userID string) string {
	var shopID string
	err := p.pool.QueryRow(pgCtx(),
		`SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`,
		uuidOrNil(userID)).Scan(&shopID)
	if err != nil {
		return ""
	}

	return shopID
}

// SetCartShop picks the shop for the cart; switching to a different shop
// wipes all lines (no carry-over). Unknown shop → ErrNotFound.
func (p *Postgres) SetCartShop(userID, shopID string) error {
	ctx := pgCtx()
	if shopID != "" {
		var one int
		err := p.pool.QueryRow(ctx, `SELECT 1 FROM shops WHERE id=$1::uuid`, uuidOrNil(shopID)).
			Scan(&one)
		if err != nil {
			return ErrNotFound
		}
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	_, err = tx.Exec(
		ctx,
		`INSERT INTO carts(user_id) VALUES($1::uuid) ON CONFLICT(user_id) DO UPDATE SET updated_at=now()`,
		uuidOrNil(userID),
	)
	if err != nil {
		if pgFK(err) {
			return ErrNotFound
		}

		return err
	}
	var cur string
	err = tx.QueryRow(ctx, `SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`, uuidOrNil(userID)).
		Scan(&cur)
	if err != nil {
		return err
	}
	if cur != shopID {
		_, err := tx.Exec(
			ctx,
			`DELETE FROM cart_items WHERE cart_user_id=$1::uuid`,
			uuidOrNil(userID),
		)
		if err != nil {
			return err
		}
		_, err = tx.Exec(
			ctx,
			`UPDATE carts SET shop_id=$2::uuid WHERE user_id=$1::uuid`,
			uuidOrNil(userID),
			uuidOrNil(shopID),
		)
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// SyncCart clamps over-qty lines to live shop stock and drops out-of-stock
// lines, persisting the result and reporting the before→after diff. The
// signature reports in-sync on DB errors, so failures are logged
// server-side to stay diagnosable.
func (p *Postgres) SyncCart(userID string) ([]CartLine, []CartLine, []CartSyncChange) {
	ctx := pgCtx()
	before := p.CartOf(userID)
	var after []CartLine
	var changes []CartSyncChange
	shopID := p.CartShopOf(userID)
	if shopID == "" {
		return before, slices.Clone(before), nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		slog.Error("cart sync begin failed", "user_id", userID, "error", err)

		return before, slices.Clone(before), nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	after, changes, err = syncDiffTx(ctx, tx, shopID, before)
	if err != nil {
		slog.Error("cart sync stock read failed", "user_id", userID, "error", err)

		return before, slices.Clone(before), nil
	}
	if len(changes) == 0 {
		return before, after, changes
	}
	err = persistSyncChangesTx(ctx, tx, userID, changes)
	if err != nil {
		slog.Error("cart sync persist failed", "user_id", userID, "error", err)

		return before, slices.Clone(before), nil
	}
	err = tx.Commit(ctx)
	if err != nil {
		slog.Error("cart sync commit failed", "user_id", userID, "error", err)

		return before, slices.Clone(before), nil
	}

	return before, after, changes
}

// syncDiffTx clamps over-qty lines to live shop stock and drops out-of-stock
// lines, reporting the before→after diff without writing.
func syncDiffTx(
	ctx context.Context,
	tx pgx.Tx,
	shopID string,
	before []CartLine,
) ([]CartLine, []CartSyncChange, error) {
	var after []CartLine
	var changes []CartSyncChange
	for _, l := range before {
		var have int
		err := tx.QueryRow(
			ctx,
			`SELECT CASE WHEN pr.in_stock THEN COALESCE((SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid),0) ELSE 0 END FROM products pr WHERE pr.id=$1::uuid`,
			uuidOrNil(l.ProductID),
			uuidOrNil(shopID),
		).Scan(&have)
		if err != nil {
			return nil, nil, err
		}
		kept, change := classifySyncLine(l, have)
		if change != nil {
			changes = append(changes, *change)
		}
		after = append(after, kept...)
		if change == nil && len(kept) == 0 {
			after = append(after, l)
		}
	}

	return after, changes, nil
}

// classifySyncLine maps one line against live stock: dropped, clamped, or kept.
func classifySyncLine(l CartLine, have int) ([]CartLine, *CartSyncChange) {
	switch {
	case have <= 0:
		return nil, &CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: 0}
	case l.Qty > have:
		return []CartLine{{ProductID: l.ProductID, Qty: have}},
			&CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: have}
	default:
		return nil, nil
	}
}

// persistSyncChangesTx writes the clamped quantities and drops emptied lines.
func persistSyncChangesTx(
	ctx context.Context,
	tx pgx.Tx,
	userID string,
	changes []CartSyncChange,
) error {
	for _, c := range changes {
		if c.After == 0 {
			_, err := tx.Exec(
				ctx,
				`DELETE FROM cart_items WHERE cart_user_id=$1::uuid AND product_id=$2::uuid`,
				uuidOrNil(userID),
				uuidOrNil(c.ProductID),
			)
			if err != nil {
				return err
			}
		}
		_, err := tx.Exec(
			ctx,
			`UPDATE cart_items SET qty=$3 WHERE cart_user_id=$1::uuid AND product_id=$2::uuid`,
			uuidOrNil(userID),
			uuidOrNil(c.ProductID),
			c.After,
		)
		if err != nil {
			return err
		}
	}

	return nil
}

// CartOf returns lines ordered by product_id (insertion order is not stored).
func (p *Postgres) CartOf(userID string) []CartLine {
	rows, err := p.pool.Query(
		pgCtx(),
		`SELECT product_id::text,qty FROM cart_items WHERE cart_user_id=$1::uuid ORDER BY product_id`,
		uuidOrNil(userID),
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []CartLine
	for rows.Next() {
		var l CartLine
		err := rows.Scan(&l.ProductID, &l.Qty)
		if err != nil {
			return out
		}
		out = append(out, l)
	}

	return out
}

// ClearCart empties the lines but keeps the picked shop (like Memory).
func (p *Postgres) ClearCart(userID string) {
	// Best-effort cleanup; cart clear must not fail the request.
	_, _ = p.pool.Exec(
		pgCtx(),
		`DELETE FROM cart_items WHERE cart_user_id=$1::uuid`,
		uuidOrNil(userID),
	)
}

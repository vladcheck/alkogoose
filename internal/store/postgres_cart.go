package store

import (
	"log"
	"slices"
)

// ReplaceCart validates every line (unknown product → ErrNotFound, qty < 1 →
// ErrConflict, per-line product check first like Memory), rejects qty above
// the picked shop's live stock, then swaps the cart.
func (p *Postgres) ReplaceCart(userID string, lines []CartLine) error {
	ctx := pgCtx()
	for _, l := range lines {
		if !p.productExists(ctx, l.ProductID) {
			return ErrNotFound
		}
		if l.Qty < 1 {
			return ErrConflict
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
	var shopID string
	err = tx.QueryRow(ctx, `SELECT COALESCE(shop_id::text,'') FROM carts WHERE user_id=$1::uuid`, uuidOrNil(userID)).
		Scan(&shopID)
	if err != nil {
		return err
	}
	if shopID != "" {
		var pids []string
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
				`SELECT pr.name, COALESCE((SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid),0)
				 FROM products pr WHERE pr.id=$1::uuid`,
				uuidOrNil(l.ProductID),
				uuidOrNil(shopID),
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
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

// CartShopOf returns the cart's picked shop id ("" when none picked).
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
func (p *Postgres) SyncCart(userID string) (before, after []CartLine, changes []CartSyncChange) {
	ctx := pgCtx()
	before = p.CartOf(userID)
	shopID := p.CartShopOf(userID)
	if shopID == "" {
		return before, slices.Clone(before), nil
	}
	tx, err := p.pool.Begin(ctx)
	if err != nil {
		log.Printf("store: SyncCart begin for user %s: %v", userID, err)

		return before, slices.Clone(before), nil
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, l := range before {
		var have int
		err := tx.QueryRow(
			ctx,
			`SELECT COALESCE((SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid),0)`,
			uuidOrNil(l.ProductID),
			uuidOrNil(shopID),
		).Scan(&have)
		if err != nil {
			log.Printf("store: SyncCart stock read for user %s: %v", userID, err)

			return before, slices.Clone(before), nil
		}
		switch {
		case have <= 0:
			changes = append(
				changes,
				CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: 0},
			)
		case l.Qty > have:
			changes = append(
				changes,
				CartSyncChange{ProductID: l.ProductID, Before: l.Qty, After: have},
			)
			after = append(after, CartLine{ProductID: l.ProductID, Qty: have})
		default:
			after = append(after, l)
		}
	}
	if len(changes) == 0 {
		return before, after, changes
	}

	for _, c := range changes {
		if c.After == 0 {
			_, err := tx.Exec(
				ctx,
				`DELETE FROM cart_items WHERE cart_user_id=$1::uuid AND product_id=$2::uuid`,
				uuidOrNil(userID),
				uuidOrNil(c.ProductID),
			)
			if err != nil {
				log.Printf("store: SyncCart drop line for user %s: %v", userID, err)

				return before, slices.Clone(before), nil
			}
		}
		_, err := tx.Exec(ctx, `UPDATE cart_items SET qty=$3 WHERE cart_user_id=$1::uuid AND product_id=$2::uuid`,
			uuidOrNil(userID), uuidOrNil(c.ProductID), c.After)
		if err != nil {
			log.Printf("store: SyncCart clamp line for user %s: %v", userID, err)

			return before, slices.Clone(before), nil
		}
	}
	err = tx.Commit(ctx)
	if err != nil {
		log.Printf("store: SyncCart commit for user %s: %v", userID, err)

		return before, slices.Clone(before), nil
	}

	return before, after, changes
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
	_, _ = p.pool.Exec(
		pgCtx(),
		`DELETE FROM cart_items WHERE cart_user_id=$1::uuid`,
		uuidOrNil(userID),
	)
}

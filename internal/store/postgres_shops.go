package store

import "context"

// ListShops returns the seed shops in fixed fulfillment order.
func (p *Postgres) ListShops() []Shop {
	shops, err := queryShops(pgCtx(), p.pool)
	if err != nil {
		return nil
	}

	return shops
}

// SeedShops inserts the fixed shop roster plus stock cells for every known
// product. Idempotent: returns the number of newly added shops.
func (p *Postgres) SeedShops() int {
	ctx := pgCtx()
	added := 0
	for i, s := range seedShopDefs() {
		tag, err := p.pool.Exec(ctx,
			`INSERT INTO shops(id,name,address_line,city,position)
			 VALUES($1::uuid,$2,$3,$4,$5) ON CONFLICT (id) DO NOTHING`,
			uuidOrNil(s.ID), s.Name, s.AddressLine, s.City, i+1)
		if err != nil {
			return added
		}
		added += int(tag.RowsAffected())
	}
	rows, err := p.pool.Query(ctx, `SELECT id::text FROM products`)
	if err != nil {
		return added
	}
	var ids []string
	for rows.Next() {
		var id string
		err = rows.Scan(&id)
		if err == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	shops := p.ListShops()
	for _, pid := range ids {
		for _, s := range shops {
			// Seed stock insert is best-effort.
			_, _ = p.pool.Exec(ctx,
				`INSERT INTO product_stock(product_id,shop_id,qty)
				 VALUES($1::uuid,$2::uuid,$3) ON CONFLICT (product_id,shop_id) DO NOTHING`,
				uuidOrNil(pid), uuidOrNil(s.ID), stockQtyFor(pid, s.ID))
		}
	}

	return added
}

// StockOf returns on-hand units for a product in a shop (0 when unknown).
func (p *Postgres) StockOf(productID, shopID string) int {
	var qty int
	err := p.pool.QueryRow(pgCtx(),
		`SELECT qty FROM product_stock WHERE product_id=$1::uuid AND shop_id=$2::uuid`,
		uuidOrNil(productID), uuidOrNil(shopID)).Scan(&qty)
	if err != nil {
		return 0
	}

	return qty
}

// queryShops lists seed shops in fixed fulfillment order.
func queryShops(ctx context.Context, db pgExec) ([]Shop, error) {
	rows, err := db.Query(
		ctx,
		`SELECT id::text,name,address_line,city FROM shops ORDER BY position,id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Shop
	for rows.Next() {
		var s Shop
		err = rows.Scan(&s.ID, &s.Name, &s.AddressLine, &s.City)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}

	return out, rows.Err()
}

// ensureShopsAndStock inserts missing seed shops and backfills missing stock
// cells for the given products with the seed rule.
// Fully idempotent (ON CONFLICT DO NOTHING).
func ensureShopsAndStock(ctx context.Context, db pgExec, productIDs []string) error {
	for i, s := range seedShopDefs() {
		_, err := db.Exec(ctx,
			`INSERT INTO shops(id,name,address_line,city,position)
			 VALUES($1::uuid,$2,$3,$4,$5) ON CONFLICT (id) DO NOTHING`,
			uuidOrNil(s.ID), s.Name, s.AddressLine, s.City, i+1)
		if err != nil {
			return err
		}
	}
	shops, err := queryShops(ctx, db)
	if err != nil {
		return err
	}
	for _, pid := range productIDs {
		for _, s := range shops {
			_, err = db.Exec(ctx,
				`INSERT INTO product_stock(product_id,shop_id,qty)
				 VALUES($1::uuid,$2::uuid,$3) ON CONFLICT (product_id,shop_id) DO NOTHING`,
				uuidOrNil(pid), uuidOrNil(s.ID), stockQtyFor(pid, s.ID))
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// StockByShop returns all current stock cells for one shop in a single query.
func (p *Postgres) StockByShop(shopID string) (map[string]int, error) {
	rows, err := p.pool.Query(
		pgCtx(),
		`SELECT product_id::text, qty FROM product_stock WHERE shop_id=$1::uuid`,
		uuidOrNil(shopID),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var qty int
		err = rows.Scan(&id, &qty)
		if err != nil {
			return nil, err
		}
		out[id] = qty
	}

	return out, rows.Err()
}

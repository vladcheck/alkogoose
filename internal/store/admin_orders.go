package store

import (
	"cmp"
	"slices"
	"strings"
)

func validAdminOrderTransition(from, to string) bool {
	return (from == orderStatusPaid && to == orderStatusDelivering) ||
		(from == orderStatusDelivering && (to == orderStatusDelivering || to == orderStatusDelivered)) ||
		(from == orderStatusDelivered && to == orderStatusDelivered)
}

func (m *Memory) ListOrders(f OrderFilter, page, pageSize int) ([]Order, int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	orders := make([]Order, 0)
	for _, o := range m.orders {
		if f.ShopID != "" && o.ShopID != f.ShopID ||
			f.Slot != "" && !strings.Contains(strings.ToLower(o.Slot), strings.ToLower(f.Slot)) ||
			f.Status != "" && o.Status != f.Status ||
			f.Query != "" && !strings.Contains(strings.ToLower(o.ID), strings.ToLower(f.Query)) {
			continue
		}
		orders = append(orders, *o)
	}
	slices.SortFunc(orders, func(a, b Order) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}

		return cmp.Compare(b.ID, a.ID)
	})

	return paginate(orders, page, pageSize), len(orders), nil
}

func (p *Postgres) ListOrders(f OrderFilter, page, pageSize int) ([]Order, int, error) {
	ctx := pgCtx()
	const where = ` FROM orders WHERE ($1='' OR COALESCE(shop_id::text,'')=$1) AND ($2='' OR position(lower($2) in lower(slot))>0) AND ($3='' OR status=$3) AND ($4='' OR position(lower($4) in lower(id::text))>0)`
	args := make([]any, 0, 6)
	args = append(args, f.ShopID, f.Slot, f.Status, f.Query)
	var total int
	err := p.pool.QueryRow(ctx, `SELECT count(*)`+where, args...).Scan(&total)
	if err != nil {
		return nil, 0, err
	}
	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := p.pool.Query(
		ctx,
		`SELECT id::text`+where+` ORDER BY created_at DESC,id DESC LIMIT $5 OFFSET $6`,
		args...)
	if err != nil {
		return nil, 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		err = rows.Scan(&id)
		if err != nil {
			rows.Close()

			return nil, 0, err
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, err
	}
	orders := make([]Order, 0, len(ids))
	for _, id := range ids {
		o, err := p.scanOrder(ctx, id)
		if err != nil {
			return nil, 0, err
		}
		orders = append(orders, o)
	}

	return orders, total, nil
}

package store

import (
	"hash/fnv"

	"github.com/google/uuid"
)

// seedShopDefs is the fixed Moscow roster in fulfillment order: center,
// north, south. IDs are deterministic (namespace hash) so Memory and
// Postgres agree without coordination.
func seedShopDefs() []Shop {
	return []Shop{
		{
			ID:          uuid.NewMD5(uuid.NameSpaceDNS, []byte("alkogoose-shop-center")).String(),
			Name:        "Alkogoose — Tverskaya",
			AddressLine: "ул. Тверская, 12, Москва",
			City:        seedCity,
		},
		{
			ID:          uuid.NewMD5(uuid.NameSpaceDNS, []byte("alkogoose-shop-north")).String(),
			Name:        "Alkogoose — Sever",
			AddressLine: "Дмитровское шоссе, 55, Москва",
			City:        seedCity,
		},
		{
			ID:          uuid.NewMD5(uuid.NameSpaceDNS, []byte("alkogoose-shop-south")).String(),
			Name:        "Alkogoose — Yug",
			AddressLine: "Каширское шоссе, 39, Москва",
			City:        seedCity,
		},
	}
}

// stockKey identifies one product×shop cell in Memory.
type stockKey struct {
	productID string
	shopID    string
}

// stockQtyFor is the deterministic seed rule: 3 + (FNV-1a32(productID|shopID)
// mod 10), i.e. every product holds 3–12 units in every shop, so the demo
// never starts empty.
func stockQtyFor(productID, shopID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(productID + "|" + shopID))

	return 3 + int(h.Sum32()%10)
}

// ensureShopsLocked inserts missing seed shops; returns them in fixed order.
// Caller must hold m.mu.
func (m *Memory) ensureShopsLocked() {
	for _, s := range seedShopDefs() {
		if _, ok := m.shopIdx[s.ID]; ok {
			continue
		}
		m.shopIdx[s.ID] = len(m.shops)
		m.shops = append(m.shops, s)
	}
}

// ensureStockLocked backfills the product's cell in every known shop.
// Caller must hold m.mu.
func (m *Memory) ensureStockLocked(productID string) {
	for _, s := range m.shops {
		k := stockKey{productID: productID, shopID: s.ID}
		if _, ok := m.stock[k]; !ok {
			m.stock[k] = stockQtyFor(productID, s.ID)
		}
	}
}

// ListShops returns the seed shops in fixed fulfillment order.
func (m *Memory) ListShops() []Shop {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Shop, len(m.shops))
	copy(out, m.shops)

	return out
}

// StockOf returns on-hand units for a product in a shop (0 when unknown).
func (m *Memory) StockOf(productID, shopID string) int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.stock[stockKey{productID: productID, shopID: shopID}]
}

// SeedShops inserts the fixed shop roster plus stock cells for every known
// product. Idempotent: returns the number of newly added shops.
func (m *Memory) SeedShops() int {
	m.mu.Lock()

	defer m.mu.Unlock()

	added := 0

	for _, s := range seedShopDefs() {
		if _, ok := m.shopIdx[s.ID]; ok {
			continue
		}
		m.shopIdx[s.ID] = len(m.shops)
		m.shops = append(m.shops, s)
		added++
	}

	for id := range m.products {
		m.ensureStockLocked(id)
	}

	return added
}

// StockByShop returns a snapshot of current stock cells for one shop.
func (m *Memory) StockByShop(shopID string) (map[string]int, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := map[string]int{}
	for key, qty := range m.stock {
		if key.shopID == shopID {
			out[key.productID] = qty
		}
	}

	return out, nil
}

-- +goose Up
-- 0003: per-shop stock with transactional decrement on payment.
--
-- shops is the fixed Moscow roster (center/north/south). The seeded ids
-- match store.seedShopDefs, so Go seeds and SQL seeds agree.
-- product_stock holds on-hand units per product x shop; the CHECK is a
-- backstop only (payments serialize on locked rows, so it never fires).
-- orders.shop_id is NULLABLE so pre-existing rows need no backfill; all new
-- orders carry a shop. Stock cells for existing products are backfilled by
-- SeedShops on startup, not here (quantities follow the Go seed rule).
CREATE TABLE shops (
  id UUID PRIMARY KEY,
  name TEXT NOT NULL,
  address_line TEXT NOT NULL DEFAULT '',
  city TEXT NOT NULL DEFAULT 'Moscow',
  position SMALLINT NOT NULL DEFAULT 0
);

CREATE TABLE product_stock (
  product_id UUID NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  shop_id UUID NOT NULL REFERENCES shops(id) ON DELETE CASCADE,
  qty INTEGER NOT NULL DEFAULT 0 CHECK (qty >= 0),
  PRIMARY KEY (product_id, shop_id)
);

ALTER TABLE orders ADD COLUMN shop_id UUID REFERENCES shops(id);

CREATE INDEX IF NOT EXISTS idx_orders_shop ON orders(shop_id);
CREATE INDEX IF NOT EXISTS idx_stock_shop ON product_stock(shop_id);

INSERT INTO shops(id,name,address_line,city,position) VALUES
  ('13c567dd-3cc2-3dd8-8cd6-6332bf83b563','Alkogoose — Tverskaya','ул. Тверская, 12, Москва','Moscow',1),
  ('e69ce6c9-0aa8-3a7f-8f1d-1ed0dc9bf501','Alkogoose — Sever','Дмитровское шоссе, 55, Москва','Moscow',2),
  ('5cec695e-141e-3909-912c-63a8eaeaf71b','Alkogoose — Yug','Каширское шоссе, 39, Москва','Moscow',3)
ON CONFLICT (id) DO NOTHING;

-- +goose Down
-- Down migration for 0003: drops per-shop stock and the orders.shop_id
-- column. Stock data is derivable (SeedShops recomputes it), so no backup.
ALTER TABLE orders DROP COLUMN IF EXISTS shop_id;
DROP TABLE IF EXISTS product_stock;
DROP TABLE IF EXISTS shops;

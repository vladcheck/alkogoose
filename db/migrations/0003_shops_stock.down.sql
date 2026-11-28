-- Down migration for 0003: drops per-shop stock and the orders.shop_id
-- column. Stock data is derivable (SeedShops recomputes it), so no backup.
ALTER TABLE orders DROP COLUMN IF EXISTS shop_id;
DROP TABLE IF EXISTS product_stock;
DROP TABLE IF EXISTS shops;

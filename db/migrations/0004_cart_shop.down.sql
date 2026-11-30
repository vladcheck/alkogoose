-- 0004 down: only applies with no unpayable orders and no picked shops.
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (status IN ('created','payment_pending','paid','delivering','delivered','cancelled'));

ALTER TABLE carts DROP COLUMN IF EXISTS shop_id;

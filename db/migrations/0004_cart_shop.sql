-- +goose Up
-- 0004: shop-aware cart + unpayable orders.
--
-- carts.shop_id is the cart's picked shop; switching shops wipes the lines
-- (enforced in the store, not by FK cascade). orders.status gains
-- 'unpayable' for orders that lost a payment-time stock race: the payment
-- stays pending (no money moves) and only RecreateOrder spins a fresh
-- order off the cart.
ALTER TABLE carts ADD COLUMN shop_id UUID REFERENCES shops(id);

ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (status IN ('created','payment_pending','paid','delivering','delivered','cancelled','unpayable'));

-- +goose Down
-- 0004 down: only applies with no unpayable orders and no picked shops.
ALTER TABLE orders DROP CONSTRAINT IF EXISTS orders_status_check;
ALTER TABLE orders ADD CONSTRAINT orders_status_check CHECK (status IN ('created','payment_pending','paid','delivering','delivered','cancelled'));

ALTER TABLE carts DROP COLUMN IF EXISTS shop_id;

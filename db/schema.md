# DB schema (0001_init)

## ER diagram

```mermaid
erDiagram
    users ||--o| profiles : has
    users ||--o{ addresses : has
    users ||--o{ media : owns
    users ||--o| carts : has
    users ||--o{ orders : places
    users ||--o{ recommendation_feedback : leaves
    carts ||--o{ cart_items : contains
    products ||--o{ cart_items : in
    products ||--o{ product_tags : tagged
    products ||--o{ product_photos : shown-in
    media ||--o{ product_photos : depicts
    orders ||--o{ order_items : contains
    products ||--o{ order_items : snapshot-of
    orders ||--|| payments : paid-by
    products ||--o{ recommendation_feedback : rated
    occasions ||--o{ products : suggest
```

## Tables

- `users` — accounts (email unique, password hash, role buyer/admin).
- `profiles` — 1:1 user profile (full name, birthdate, avatar ref).
- `addresses` — user delivery addresses (default flag).
- `media` — uploaded objects (pending/confirmed lifecycle).
- `products` — catalog items (SKU unique, kind, price in minor units + RUB).
- `product_tags` — product tag pairs (composite PK).
- `product_photos` — product↔media ordering (composite PK).
- `occasions` — occasion dictionary (slug PK).
- `carts` — 1:1 user cart.
- `cart_items` — cart lines (qty, price snapshot).
- `orders` — orders with status, address snapshot, total.
- `order_items` — order lines (name + price snapshot).
- `payments` — 1:1 order payment (idempotency key unique).
- `recommendation_feedback` — rating 1–5 per recommendation request/product.

## Enum mapping (proto → TEXT CHECK)

Enums are stored as `TEXT` with `CHECK` constraints (no native PG enums, to keep migrations simple):

- `Role` → `users.role`: `buyer`, `admin`
- `ProductKind` → `products.kind`: `wine`, `beer`, `spirits`, `liqueur`, `champagne`, `cider`
- `OrderStatus` → `orders.status`: `created`, `payment_pending`, `paid`, `delivering`, `delivered`, `cancelled`
- `PaymentStatus` → `payments.status`: `pending`, `succeeded`, `failed`, `refunded`, `partially_refunded`
- `media.status` (no proto enum yet): `pending`, `confirmed`

Money: `BIGINT` minor units + `CHAR(3)` currency (`RUB` default). PKs: `UUID DEFAULT gen_random_uuid()` (`pgcrypto`).

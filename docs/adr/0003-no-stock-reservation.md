# No stock reservation; first successful payment wins

Status: accepted

Per-shop stock already decrements atomically at payment success (`MarkPaymentSucceeded` verifies every line before touching anything). With user-picked shops, two buyers can still create orders against the same last units; we deliberately add **no** hold at order creation.

## Considered Options

- **Hold with expiry**: reserve units at order creation, release after N minutes. Rejected: needs reservation state, a clock, expiry sweeps, and failure modes for every crash between create and pay — heavy machinery for a corner that the pay-time check already closes correctly.
- **No hold (chosen)**: races resolve at payment; the loser gets a stock-conflict naming the dead lines, their order is marked unpayable, and the UI offers one-tap recreate from the current cart.

## Consequences

- A created order is not a promise of goods, only of price snapshot: payment is the single point where stock moves.
- Losing the race surfaces as an explicit, actionable error — never silent, never charged.
- Switching shops wipes the cart (separate decision), so cross-shop reservation conflicts cannot accumulate.

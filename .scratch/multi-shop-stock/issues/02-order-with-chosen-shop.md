# 02: Order creation with chosen shop

**What to build:** Creating an order uses the cart's picked shop instead of the server auto-assigning one. An order whose lines the shop cannot fully cover is refused; payment keeps its atomic all-or-nothing decrement, and losing a stock race returns a conflict naming the dead lines with the order marked unpayable. End-to-end buy-at-one-shop, verifiable without any UI.

**Blocked by:** 01 (Shop-aware server cart).

**Status:** ready-for-agent

- [ ] Order creation takes the cart's shop; the auto-assign fallback is gone
- [ ] Unfulfillable orders are refused before anything is written
- [ ] Lost payment race returns the dead lines by name; the order is marked unpayable and no money moves
- [ ] API-level tests cover chosen-shop creation, refusal, and the lost-race conflict

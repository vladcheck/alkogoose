# 06: Lost-race conflict and one-tap recreate

**What to build:** Losing the payment race (no reservation by design, see ADR-0003) is explicit and recoverable: the payment screen names the dead lines, the order stays unpayable, and one action rebuilds a fresh order from the current cart minus the dead lines. No money moves, no mystery failure.

**Blocked by:** 02 (Order creation with chosen shop).

**Status:** ready-for-agent

- [ ] Lost race surfaces a stock-conflict naming the dead lines (not a generic error)
- [ ] The conflicted order cannot be paid afterwards
- [ ] One-tap recreate builds a new order from the current cart without the dead lines
- [ ] No charge exists for the failed payment attempt

# 05: Cart sync preview and silent checkout drop

**What to build:** When other buyers shrink your lines, you learn about it on your next cart-page visit: revalidation clamps over-qty lines and auto-drops out-of-stock ones, then a scrollable before→after preview explains what changed. Going to checkout silently drops remaining out-of-stock lines and is blocked entirely when nothing remains (button and backend agree).

**Blocked by:** 01 (Shop-aware server cart), 02 (Order creation with chosen shop).

**Status:** ready-for-agent

- [ ] Cart-page visit revalidates every line against live shop stock
- [ ] Any change triggers the before→after preview popup (old count → new count per line)
- [ ] Dropped lines need no action; out-of-stock lines are removal-only while visible
- [ ] Checkout drops out-of-stock lines silently and is impossible with an empty cart

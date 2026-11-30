# 07: Pickup checkout

**What to build:** Checkout matches the pickup model: the order address comes from the picked shop automatically (read-only, no address dropdown, no new-address form on the order path) and the slot is kept as the pickup window. Saved user addresses are untouched outside the order path.

**Blocked by:** 02 (Order creation with chosen shop), 03 (Shop picking UX).

**Status:** ready-for-agent

- [ ] Checkout shows the picked shop's address read-only; no address step
- [ ] Slot selection remains as the pickup window
- [ ] Placed orders carry the shop, its address snapshot, and the slot
- [ ] Existing saved addresses still work wherever they are used outside checkout

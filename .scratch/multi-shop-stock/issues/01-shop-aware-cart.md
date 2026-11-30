# 01: Shop-aware server cart

**What to build:** The cart lives at exactly one picked shop. Setting the shop binds it to the cart; asking for more units than the shop holds is rejected with the live count; picking a different shop wipes the lines. This is the invariant core everything else builds on.

**Blocked by:** None (can start immediately).

**Status:** ready-for-agent

- [ ] Cart carries the picked shop; readable alongside the lines
- [ ] Writing a line with qty above that shop's stock is rejected with the live count (no silent clamp)
- [ ] Setting a new shop wipes all lines (no carry-over, no revalidation)
- [ ] API-level tests cover bind, reject-with-count, and wipe-on-switch

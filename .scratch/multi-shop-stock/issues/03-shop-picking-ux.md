# 03: Shop picking UX

**What to build:** Two doors into the same pick path. Tapping add-to-cart with no shop picked opens the shop picker; the header search suggests matching shops (at most 3) and choosing one picks it too — including the confirm step when the cart is non-empty (confirm wipes per the cart rules). After picking, the catalog reloads bound to that shop.

**Blocked by:** 01 (Shop-aware server cart).

**Status:** ready-for-agent

- [ ] Add-to-cart with no picked shop opens the picker instead of adding
- [ ] Header search suggests shops by name/address (max 3) and selects through the same pick path
- [ ] Picking with a non-empty cart asks for confirm, then wipes and rebinds
- [ ] Catalog reloads scoped to the picked shop after every pick

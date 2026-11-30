# 04: Mock and stock-hinted catalog

**What to build:** Before a shop is picked, the catalog shows a stable teaser (first 6 products per kind, prices shown, zero availability signals) where every add attempt opens the shop picker. After picking, the full listing shows per-item stock hints for that shop and out-of-stock adds are disabled inline — informative, never a popup.

**Blocked by:** 01 (Shop-aware server cart).

**Status:** ready-for-agent

- [ ] Pre-pick catalog is the stable first-6-per-kind teaser with no availability shown
- [ ] Every add attempt pre-pick opens the shop picker
- [ ] Post-pick listing carries per-item stock hints for the picked shop
- [ ] Out-of-stock items cannot be added (disabled inline, no notification)

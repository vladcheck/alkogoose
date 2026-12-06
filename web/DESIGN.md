# DESIGN.md - Алкогусь витрина

## Context (from discovery)

- Artifact type: ecommerce + settings/admin (admin console region)
- Positioning: creative-premium utilitarian (character storefront, professional admin)
- Audience: покупатели 18+ сети алкомаркетов + админы сети | Primary action: довести покупку до оплаты
- Adjectives: выдержанный, тёмный, точный, характерный, спокойный
- Visual word translations:
  - выдержанный -> сдержанная палитра выдержки (янтарь, вино, чернила), ничего неонового
  - тёмный -> near-black база, светлый текст, глубина через lightness-ступени
  - точный -> моноширинные цены/артикулы, tabular-nums в таблицах, hairline-линейки
  - характерный -> display-серфиф Fraunces для H1 и ценников, латунный ярлык цены
  - спокойный -> приглушённые семантические цвета, motion только ease-out до 250ms
- Aesthetic essence (3 words): тёмная полка, точная цена
- Single-minded proposition: ночная витрина где каждая цена выглядит выгравированной
- Archetype: Sage + Ruler
- References: admire Vivino (плотная винная карточка, факты рядом с ценой), Monocle shop (сдержанный editorial-commerce); avoid generic purple-gradient SaaS, Inter-default dashboards
- Mode: dark only | Density: balanced (catalog), dense (admin tables)
- Constraints: React 19 + Vite 6 + TS strict, plain CSS custom properties, WCAG 2.2 AA, RU locale, цены RUB minor
- System law (2026-12-06): no page-scoped repaints. The same component renders identically on every page; page-scoped CSS may only do layout (position, size, rhythm, responsive). Paint (color, type, radius, borders) comes from the kit and tokens only. Per-page spec color overlays (vibe/profile/catalog-filters/product) existed until this date and were retired by user decision.

## Aesthetic

- Direction: bespoke "Cellar Shelf" (тёмная полка погреба)
- Defining trait: всё строится как полка — горизонтальные ряды, hairline-разделители, ярлыки
- Signature move: ценник-полка — цена как латунный ярлык (янтарная плашка, скошенный угол clip-path, Fraunces)

## Typography

- Display: Fraunces | source: Google | license: OFL
- Body: Source Sans 3 | source: Google | license: OFL
- Mono: IBM Plex Mono | source: Google | license: OFL
- Scale: ratio 1.25 Major Third, base 16px
  | step | size | line-height | use |
  | display | 48px | 1.05 | hero H1 |
  | h1 | 34px | 1.15 | page title |
  | h2 | 26px | 1.25 | section |
  | h3 | 20px | 1.35 | card title |
  | body | 16px | 1.6 | text |
  | small | 14px | 1.5 | meta |
  | tiny | 12px | 1.4 | labels, table meta |
- Weights: 400/600/700 (Fraunces 600 display, 700 price) | Measure: 65-75ch | Tracking: display -0.01em, labels +0.06em uppercase

## Color

- Strategy: винтажно-погребная гамма вместо индиго-дефолта; янтарь выдержки как единственный громкий цвет
- Distribution: 60 neutral-ink / 30 wine-surface / 10 amber-accent
- Palette (role -> OKLCH | hex):
  - bg: oklch(0.17 0.02 160) | #161a18
  - surface: oklch(0.22 0.025 160) | #202624
  - surface-2: oklch(0.26 0.03 160) | #282f2c
  - wine-band: oklch(0.24 0.05 20) | #332227
  - fg: oklch(0.93 0.01 100) | #ece7db
  - muted: oklch(0.68 0.02 100) | #a8a294
  - border: oklch(0.32 0.02 160) | #39423f
  - accent: oklch(0.75 0.15 75) | #d9a441
  - accent-fg: oklch(0.22 0.03 75) | #2b2113
  - success: oklch(0.65 0.12 150) | #5da87a
  - warning: oklch(0.72 0.13 80) | #c99a4b
  - error: oklch(0.62 0.16 25) | #c96a5e
- Dark mode overrides: n/a (dark only)

## Spacing, radius, shadow

- Spacing base: 4px, scale: 1,2,3,4,6,8,12,16 (4..64px)
- Radius: 2px (controls, tables, tags — inputs, checkboxes, buttons, badges, steppers) and 10px (product cards, modals, form cards); 16px pill reserved for round chips (cart badge, quantity stepper) and the product gallery
- Shadow approach: defined edge only -> 1px var(--border), no diffuse shadows anywhere (toasts included)

## Layout and composition

- Grid: 12-col, max 1200px, gutters 24px, margins 24px (16 mobile)
- Spacing rhythm: tight within card (8-12), loose between sections (48-64)
- Signature layout move: каталог — фильтры как вертикальная «полка» слева (240px sticky), сетка карточек 3-4 в ряд
- Density: balanced catalog / dense admin | Scanning: F (catalog), Z (product/checkout)
- Responsive: desktop-first (админка табличная) | breakpoints: 1024, 768, 520

## Components and states

- Button hierarchy: primary filled amber / secondary outline / danger outline-red / ghost text; states hover (brightness +8%), active (translateY 1px), focus (ring), disabled (40% opacity), loading (spinner + aria-busy). The cart-checkout link and all page CTAs reuse this exact primary recipe — no page-specific button paints.
- Fields: ONE treatment everywhere (kit `input/textarea/select` rule) — surface fill, 2px radius, amber focus border; labels/legends uppercase tiny muted with +0.06em tracking; placeholders muted. Catalog filters, vibe form, checkout and admin share it.
- Headings: every page title is the global h1 (Fraunces 34) and section headings the global h2/h3 — no page-scoped heading overrides.
- Badges: cellar-tag shape constant across tones (border, clip-path corner, Fraunces tiny uppercase); tone changes only text/border color (success/warning/error/info).
- PriceTag: the brass clip-path tag everywhere it renders; only size scales — card 2/3 body, cart/checkout totals --step-h2, product hero --step-product-price (40px).
- Product tag chips render as Badge (info tone), not bespoke spans.
- Tables: left text, right tabular-nums money, hairline row separators, sticky header in admin, row hover surface-2
- Overlays: modal for confirm destructive + product quick view; focus trap + return; esc closes
- Empty / loading / error: empty — centered muted text + primary CTA; loading — skeleton opacity pulse; error — banner with retry button
- Focus ring: 2px solid var(--accent), offset 2px

## Motion

- Duration scale: instant 0 / fast 120ms / normal 200ms / slow 250ms
- Easing: --ease-out: cubic-bezier(0.16, 1, 0.3, 1)
- What animates: transform/opacity only | reduced-motion: fade swap 0ms layout
- Signature motion: none (restraint is the move)

## Iconography

- Set: lucide-react (outline), one set across the app | grid: 24px | stroke: 2px (library default, never mixed) | caps/joins: round
- Original pick was Tabler inline SVG; lucide kept for tree-shaking and prop API. Visual delta at 13-20px usage sizes is negligible; the icons do not carry the look (type + amber + price tags do).
- Sizes in use: 13 (card steppers), 18 (footer socials), 20 (header cart) — no emoji icons, no scaling far beyond design size.

## Imagery and illustration

- Mode: product photography (backend photo_urls; fallback — монограмма вида напитка на wine-band)
- Rules: 4:5 aspect, object-fit cover, 10px radius on cards
- Avoid: stock люди-с-бокалами, gradient blobs, AI-рендеры бутылок
- Text-over-image contrast: bottom scrim oklch(0.1 0 0 / 0.65) + off-white text

## Dark mode (if in scope)

- Base bg: L 0.17 | fg: L 0.93 off-white | elevation ramp: 0.17/0.22/0.26 lightness steps
- Accent (dark): amber 0.75 (single mode, no sibling) | border: lighter than surface

## Accessibility

- Contrast: AA verified (fg/bg 12.4, muted/bg 5.1, accent-fg/accent 7.8) | Focus: visible ring, managed in modal
- Keyboard: fully operable (roving tabindex in filters, esc closes) | Targets: >=24px, 44 in cart/catalog CTA
- Color independence: yes (status = icon + text, never color alone) | Reduced motion: yes

## Tokens (source of truth)

```css
:root {
  --font-display: "Fraunces", Georgia, serif;
  --font-body: "Source Sans 3", system-ui, sans-serif;
  --font-mono: "IBM Plex Mono", ui-monospace, monospace;
  --step-display: 48px;
  --step-h1: 34px;
  --step-h2: 26px;
  --step-h3: 20px;
  --step-body: 16px;
  --step-small: 14px;
  --step-tiny: 12px;
  --sp-1: 4px;
  --sp-2: 8px;
  --sp-3: 12px;
  --sp-4: 16px;
  --sp-6: 24px;
  --sp-8: 32px;
  --sp-12: 48px;
  --sp-16: 64px;
  --r-sharp: 2px;
  --r-card: 10px;
  --bg: oklch(0.17 0.02 160);
  --surface: oklch(0.22 0.025 160);
  --surface-2: oklch(0.26 0.03 160);
  --wine: oklch(0.24 0.05 20);
  --fg: oklch(0.93 0.01 100);
  --muted: oklch(0.68 0.02 100);
  --border: oklch(0.32 0.02 160);
  --accent: oklch(0.75 0.15 75);
  --accent-fg: oklch(0.22 0.03 75);
  --success: oklch(0.65 0.12 150);
  --warning: oklch(0.72 0.13 80);
  --error: oklch(0.62 0.16 25);
  --ease-out: cubic-bezier(0.16, 1, 0.3, 1);
  --dur-fast: 120ms;
  --dur-normal: 200ms;
  --dur-slow: 250ms;
}
```

- Adapter: plain CSS custom properties (see adapters.md). File layout (2026-12-06): `src/ui/base.css` (element defaults: links, type scale, reduced-motion), `src/ui/components/<Component>.css` colocated with each kit component (keyframes live with their owner), `src/ui/layout.css` (site + admin shells), `src/ui/catalog.css` colocated with the shared catalog module (filter rail, product grid), and page CSS next to each page (`routes/**/*.tsx`). `main.tsx` imports sheets in cascade order (tokens → base → kit → layout → responsive); per-component files never re-paint another component.

## Cards and surfaces

- Cards/surfaces: 1px border XOR shadow (border always, shadow never), 10px radius product / 2px data, padding 16-24 | nesting: avoid cards-in-cards (use hairline sections)

## Slop audit

- Date: 2026-11-03 | Result: pass (pre-build audit)
- Notes: no Inter/Roboto primary (Fraunces + Source Sans 3); no indigo/violet; no hero+3-cards template (shelf layout); no gradient text; no glassmorphism; radius <= 10px; motion restrained; mono numerals for prices

## Slop audit (post-build, 2026-12-06)

- Date: 2026-12-06 | Result: fixed 9 tells, pass
- Scope: full UI layer (kit + all storefront/admin pages), verified against slop-checklist.md after the build; 255/255 unit tests, lint and typecheck green after fixes.
- Fixed (code):
  1. Skeleton shimmer was a gradient sweep animating background-position -> opacity pulse on --surface-2 (motion rule: transform/opacity only; DESIGN.md said pulse).
  2. Toast had hairline border AND diffuse shadow -> defined edge only; --shadow-toast token deleted.
  3. Main content container was 80dvw (unbounded on ultrawide) -> capped at --w-catalog 1200px per the grid rule; --w-page deleted.
  4. Admin shell had no width cap and an unstyled nav -> same 1200px cap, header-grammar nav (muted links, 44px targets, hairline rule).
  5. Cart page repaint (agent-invented, no spec): #f5a623 CTA, #ff4d4d remove, #222222 stepper, #333 borders, 12/20px radii, font-weight 500 (weight never loaded) -> all tokens; CTA now matches the kit primary recipe exactly.
  6. Checkout page repaint: system-ui heading, raw monospace, #111/#cfcfcf/#a0a0a0/#333/#fff literals, 32px/24px/13px off-scale sizes, 8px/12px radii -> kit field/label/heading treatments; totals keep the brass PriceTag at --step-h2.
  7. Per-page spec overlays retired (user decision: same component = same style on every page): vibe form (#000/#333/#ccc/#555 fields, #e5b34c CTA, sans h1 24px), catalog filters (#1a1a1a/#333 fields, 6px radius, sans h1 28px, 13px labels), profile (24px sans headings), product (#ccc meta, #222 chips, #333 rules, #444 stepper, 36px sans h1) -> global h1 Fraunces, kit field treatment, token borders everywhere; --cta-bg/--cta-fg/--vibe-_/--pill-success-_/--step-profile-title/--step-product-title/--r-cta tokens deleted.
  8. Badge success tone was a different component shape (borderless Material-green pill #4CAF50) -> all tones share the cellar-tag shape; only text/border color varies (token green).
  9. PriceTag was stripped back to plain text in cart lines/totals and the product hero -> the brass tag renders everywhere it is used; only size scales (card 2/3 body, totals --step-h2, product hero --step-product-price).
- Deliberate, documented exceptions: data-URI select chevron uses the --fg hex literal (currentColor cannot enter a data-URI); modal animates in only (no exit animation) — acceptable for confirm dialogs, noted.
- Story audit surfaces repaired alongside: CatalogPage story lacked the ShopPickProvider decorator (rendered the error surface since the shop-pick feature landed) and two stale story expectations (filters draft+Apply, localized login error) were aligned — `test:stories` is green (62/62).
- Accessibility gate: focus ring 2px --accent offset 2 on :focus-visible globally; 44px targets in header nav, cart controls, pagination, admin nav; form labels associated (label/legend + aria-label on range inputs); AA contrast held after unification (muted on surface ~4.6:1, success/warning/error tag text ~4.5-5:1).
- Signature move check: ценник-полка now present in exactly one form — the brass clip-path PriceTag — on cards, cart lines, totals and the product hero.

## Changelog

- 2026-11-03: initial system (Cellar Shelf), dark-only, amber accent
- 2026-12-06: post-build slop audit + unification pass. System law added: no page-scoped repaints — page CSS does layout only, kit/tokens decide paint. Per-page spec color/type overlays retired; kit field/label/heading/badge/price-tag treatments are the single source. Skeleton = opacity pulse; toast = border only; content capped at 1200px; admin shell styled; icons reconciled to lucide-react (24px grid, 2px stroke) instead of Tabler.

```

- Adapter: plain CSS | Aesthetic: Cellar Shelf (bespoke dark cellar)
```

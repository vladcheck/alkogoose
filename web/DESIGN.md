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
- Radius: 2px (tables, inputs, tags) and 10px (product cards, modals)
- Shadow approach: defined edge only -> 1px var(--border), no diffuse shadows anywhere

## Layout and composition

- Grid: 12-col, max 1200px, gutters 24px, margins 24px (16 mobile)
- Spacing rhythm: tight within card (8-12), loose between sections (48-64)
- Signature layout move: каталог — фильтры как вертикальная «полка» слева (240px sticky), сетка карточек 3-4 в ряд
- Density: balanced catalog / dense admin | Scanning: F (catalog), Z (product/checkout)
- Responsive: desktop-first (админка табличная) | breakpoints: 1024, 768, 520

## Components and states

- Button hierarchy: primary filled amber / secondary outline / danger outline-red / ghost text; states hover (brightness +8%), active (translateY 1px), focus (ring), disabled (40% opacity), loading (spinner + aria-busy)
- Inputs: visible label above, 2px radius, border default, amber border on focus, error red border + message below; validation on submit + inline after touch
- Tables: left text, right tabular-nums money, hairline row separators, sticky header in admin, row hover surface-2
- Overlays: modal for confirm destructive + product quick view; focus trap + return; esc closes
- Empty / loading / error: empty — centered muted text + primary CTA; loading — skeleton shimmer (opacity pulse, no gradient sweep); error — banner with retry button
- Focus ring: 2px solid var(--accent), offset 2px

## Motion

- Duration scale: instant 0 / fast 120ms / normal 200ms / slow 250ms
- Easing: --ease-out: cubic-bezier(0.16, 1, 0.3, 1)
- What animates: transform/opacity only | reduced-motion: fade swap 0ms layout
- Signature motion: none (restraint is the move)

## Iconography

- Set: Tabler (outline) via inline SVG, hand-picked per usage | grid: 24px | stroke: 1.8px | caps/joins: round | radius match: yes (2px)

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

- Adapter: plain CSS custom properties (see adapters.md)

## Cards and surfaces

- Cards/surfaces: 1px border XOR shadow (border always, shadow never), 10px radius product / 2px data, padding 16-24 | nesting: avoid cards-in-cards (use hairline sections)

## Slop audit

- Date: 2026-11-03 | Result: pass (pre-build audit)
- Notes: no Inter/Roboto primary (Fraunces + Source Sans 3); no indigo/violet; no hero+3-cards template (shelf layout); no gradient text; no glassmorphism; radius <= 10px; motion restrained; mono numerals for prices

## Changelog

- 2026-11-03: initial system (Cellar Shelf), dark-only, amber accent

```

- Adapter: plain CSS | Aesthetic: Cellar Shelf (bespoke dark cellar)
```

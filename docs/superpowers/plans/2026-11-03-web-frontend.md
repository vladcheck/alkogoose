# Web Frontend Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the «Алкогусь» dark storefront SPA covering all 35 BFF operations, fully tested (unit + component + e2e + browser QA).

**Architecture:** React 19 + Vite 6 + Router 7 SPA in `web/`; hand-written typed fetch client 1:1 with swagger.yaml; session context with 401 auto-refresh; zone pages; Go gateway serves `web/dist` via embed.

**Tech Stack:** Vite 6, React 19, React Router 7, TS strict, Vitest + Testing Library + MSW, Playwright, eslint, plain CSS tokens.

**Spec:** docs/superpowers/specs/2026-11-03-web-frontend-design.md + web/DESIGN.md (design source of truth) + api/swagger.yaml (API source of truth).

## Global Constraints

- All TS strict, no `any` in src (tests may use minimal any with eslint-disable + comment).
- API types 1:1 with swagger.yaml schema names (Money, Page, User, ProductCard...); snake_case wire keys preserved.
- No secrets in frontend; API base via VITE_API_BASE (default /v1).
- Every page: loading skeleton + empty + error+retry states; errors show backend `message`, never alert().
- DESIGN.md tokens win on any drift; dark-only; amber accent; Fraunces/Source Sans 3/IBM Plex Mono.
- TDD: failing Vitest test first per unit/component; Playwright specs written before final polish, all green.
- Conventional Commits; no AI attribution.

## Review Focus

- 401 on expired access token triggers exactly one refresh + retry; parallel 401s queue behind a single refresh.
- PUT /v1/cart sends the FULL item list (qty>=1 ints); cart page never sends per-item PATCH (no such op).
- Admin routes redirect non-admin to / with a notice, not a blank page or 403 crash.
- Checkout with empty cart is unreachable (button disabled + route guard) — backend 422 is last resort, not UX.
- Price formatting: amount_minor int → «1 500 ₽» via Intl, never float division display bugs.

---

### Task F0: Scaffold — web shell, api client, auth, ui kit

**Files:**

- Create: `web/package.json`, `web/.nvmrc`, `web/index.html`, `web/vite.config.ts`, `web/vitest.config.ts`, `web/tsconfig.json`, `web/eslint.config.js`, `web/README.md`
- Create: `web/src/main.tsx`, `web/src/App.tsx`, `web/src/router.tsx`
- Create: `web/src/api/types.ts`, `web/src/api/client.ts`, `web/src/api/endpoints.ts`
- Create: `web/src/auth/storage.ts`, `web/src/auth/session.tsx`, `web/src/auth/guards.tsx`
- Create: `web/src/ui/tokens.css`, `web/src/ui/components.tsx`, `web/src/ui/layout.tsx`
- Create: `web/src/test/setup.ts`, `web/src/test/handlers.ts`, `web/src/test/factories.ts`
- Test: `web/src/api/*.test.ts(x)`, `web/src/auth/*.test.tsx`, `web/src/ui/*.test.tsx`

**Interfaces:**

- Consumes: api/swagger.yaml (contract), web/DESIGN.md (tokens).
- Produces: `ApiClient` (request with auto-refresh), `useSession()`, `<RequireAuth>`, `<RequireAdmin>`, UI kit (Button/Input/Card/Table/Badge/Skeleton/Banner/Modal/PriceTag), MSW handlers + factories for zones.

- [ ] **Step 1: Scaffold package + configs (pinned versions §plan header).**
- [ ] **Step 2 (TDD): api client tests (401→refresh→retry once, queue, abort, error envelope) → implement.**
- [ ] **Step 3 (TDD): session tests (login/logout/me/role/persist) → implement.**
- [ ] **Step 4 (TDD): UI kit snapshot + state tests → implement per DESIGN.md.**
- [ ] **Step 5: `npm ci && npx tsc --noEmit && npx eslint . && npx vitest run` — all green.**
- [ ] **Step 6: Commit** `test: scaffold web app shell with api client and ui kit` — wait, use `feat(web): scaffold app shell with api client and ui kit`.

### Task F1: Zone public — catalog, product, vibe, auth pages

**Files:**

- Create: `web/src/routes/public/*.tsx` + `*.test.tsx` (Catalog, Product, Vibe, Login, Register, NotFound).

**Interfaces:**

- Consumes: F0 (client, session, UI kit, MSW).
- Produces: 6 public routes wired in router.tsx.

- [ ] **Step 1 (TDD): MSW-backed tests per page (happy + loading + empty + error).**
- [ ] **Step 2: Implement pages; filters sync to URL search params; vibe уточнить = append + re-POST.**
- [ ] **Step 3: `npx vitest run src/routes/public && npx tsc --noEmit` green.**
- [ ] **Step 4: Commit** `feat(web): add public catalog vibe and auth pages`

### Task F2: Zone private — cart, checkout, orders, profile

**Files:**

- Create: `web/src/routes/private/*.tsx` + `*.test.tsx` (Cart, Checkout, Orders, Order, Profile).

**Interfaces:**

- Consumes: F0. Produces: 5 guarded routes.

- [ ] **Step 1 (TDD): MSW-backed tests per page incl. guard redirects.**
- [ ] **Step 2: Implement; cart PUT full-list; checkout guard on empty cart; avatar via uploads.**
- [ ] **Step 3: vitest + tsc green.**
- [ ] **Step 4: Commit** `feat(web): add private cart checkout orders profile pages`

### Task F3: Zone admin — users, products, orders

**Files:**

- Create: `web/src/routes/admin/*.tsx` + `*.test.tsx` (AdminUsers, AdminProducts, AdminOrders).

**Interfaces:**

- Consumes: F0. Produces: 3 admin routes.

- [ ] **Step 1 (TDD): MSW-backed tests incl. RequireAdmin redirect for buyer.**
- [ ] **Step 2: Implement tables + role assign + product form + status/refund.**
- [ ] **Step 3: vitest + tsc green.**
- [ ] **Step 4: Commit** `feat(web): add admin console pages`

### Task F4: Integrate — static serving, Dockerfile, CI, e2e

**Files:**

- Create: `internal/gateway/static.go`, `web/e2e/*.spec.ts`, `web/playwright.config.ts`
- Modify: `Dockerfile`, `docker-compose.yml`, `.github/workflows/ci.yml`, `Makefile`, `README.md`, `cmd/gateway/main.go` (if needed for static route).

**Interfaces:**

- Consumes: F0-F3 (web/dist buildable).
- Produces: prod serving + CI web/web-e2e jobs + green e2e.

- [ ] **Step 1: embed web/dist in gateway with SPA fallback (non-/v1 → index.html), immutable /assets.**
- [ ] **Step 2: Dockerfile node stage + compose comment; README section.**
- [ ] **Step 3: CI web + web-e2e jobs; Makefile targets.**
- [ ] **Step 4 (TDD-ish): Playwright specs (guest/buyer/profile/admin/guards) green vs live gateway.**
- [ ] **Step 5: `npm run build && go build ./... && npx playwright test` green.**
- [ ] **Step 6: Commit** `feat(web): serve spa from gateway with e2e and ci`

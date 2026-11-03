# @alkogoose/web — «Алкогусь» витрина

React 19 + Vite 6 + React Router 7 + TS strict.

## Запуск

```bash
npm ci
npm run dev      # dev-сервер, /v1 проксируется на localhost:8080
npm run build    # прод-сборка в dist/
```

Env: `VITE_API_BASE` (default `/v1`).

## Проверки

```bash
npm run typecheck  # tsc --noEmit
npm run lint       # eslint
npm run coverage   # vitest --coverage
```

## E2E (Playwright)

5 specs in `e2e/` run against the gateway-served SPA
(`playwright.config.ts`: gateway on `:18180`, `ALKO_GOOSE_WEB_DIR=web/dist`,
seed admin `admin@alkogoose.local` / `admin123`).

```bash
npm run build        # dist/ must exist — gateway serves it
npx playwright test  # guest, buyer, profile, admin, guards
```

Ports: `:18180` gateway (e2e only; dev uses `:8080`).
Screenshots on failure only (`test-results/`).

## Слои

- `src/api/` — типизированный fetch-клиент 1:1 со `swagger.yaml`
- `src/auth/` — контекст сессии, guards
- `src/ui/` — токены, компоненты, layout
- `src/test/` — MSW-хендлеры, фабрики

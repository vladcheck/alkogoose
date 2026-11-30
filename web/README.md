# @alkogoose/web — «Алкогусь» витрина

React 19 + Vite 8 + React Router 7 + TS strict.

```bash
pnpm install --frozen-lockfile
pnpm run dev      # dev-сервер, /v1 проксируется на localhost:8080
pnpm run build    # прод-сборка в dist/
```

Проще из корня репозитория: `make dev` — поднимет и gateway
(`:8080`, seed-данные), и dev-сервер одним процессом; `pnpm run dev`
сам по себе требует запущенного gateway на `:8080`.

Из Docker (корень репозитория): `docker compose --profile frontend up
frontend storybook swagger` — vite dev-сервер (:5173, HMR, `/v1`
проксируется на `http://gateway:8080` через `VITE_API_TARGET`), storybook
(:6006), swagger-ui (:8081, читает `api/swagger.yaml` при каждой
загрузке страницы). Исходники примонтированы (bind mounts), пересборка
образов после правок не нужна.

Env: `VITE_API_BASE` (default `/v1`).

## Проверки

```bash
pnpm run typecheck  # tsc --noEmit
pnpm run lint       # oxlint + oxfmt --check
pnpm run coverage   # vitest --coverage
```

## E2E (Playwright)

5 specs in `e2e/` run against the gateway-served SPA
(`playwright.config.ts`: gateway on `:18180`, `ALKO_GOOSE_WEB_DIR=web/dist`,
seed admin `admin@alkogoose.local` (per-run generated password, never committed)).

```bash
pnpm run build        # dist/ must exist — gateway serves it
pnpm exec playwright test  # guest, buyer, profile, admin, guards
```

Ports: `:18180` gateway (e2e only; dev uses `:8080`).
Screenshots on failure only (`test-results/`).

## Слои

- `src/api/` — типизированный fetch-клиент 1:1 со `swagger.yaml`
- `src/auth/` — контекст сессии, guards
- `src/ui/` — токены, компоненты, layout
- `src/test/` — MSW-хендлеры, фабрики

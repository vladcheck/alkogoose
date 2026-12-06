# alkogoose

## Web frontend

React 19 + Vite SPA in `web/`, served by the gateway from `web/dist`
(see `internal/gateway/static*.go`).

```bash
# dev: gateway (:8080, seed data) + vite (HMR, /v1 proxied) in one terminal
make dev

# or run each side manually in two terminals:
# ALLOW_INSECURE_DEV=1 PORT=8080 go run ./cmd/gateway
# cd web && pnpm install --frozen-lockfile && pnpm run dev
```

```bash
# docker dev flow (frontend profile): vite HMR :5173, storybook :6006,
# swagger-ui :8081 (api/swagger.yaml), gateway api :8080.
# sources are bind-mounted, so edits reflect without rebuilds.
docker compose --profile frontend up frontend storybook swagger
# vite proxies /v1 to http://gateway:8080 inside compose
# (local `pnpm dev` still defaults to http://localhost:8080 via VITE_API_TARGET)
```

```bash
# after each commit: migrate-if-needed (fresh volumes only; skips when
# public.products exists), rebuild, wait for healthy, and smoke-verify
# (catalog total 203, :6006/:8081 reachable, buyer login + Moscow default address).
# Refuses on a dirty tree unless ALLOW_DIRTY=1 (local-only throwaway runs).
./scripts/redeploy.sh # or: make redeploy
```

```bash
# prod: embedweb build (Docker does this automatically)
cd web && pnpm run build
go build -tags embedweb ./...

# or: ALKO_GOOSE_WEB_DIR=web/dist go run ./cmd/gateway
```

Tests: `pnpm run coverage` (vitest, 108 tests), `pnpm run lint`,
`pnpm run typecheck`, `pnpm exec playwright test` (5 e2e specs vs live gateway,
seed admin `admin@alkogoose.local` (password from `SEED_ADMIN_PASSWORD`,
generated per-run for e2e, generated dev-only default under `ALLOW_INSECURE_DEV=1`)).

## gRPC ports

See [proto/README.md](proto/README.md): AuthService 9001 … PaymentService 9009. REST BFF: 8080.

## Подбор по вайбу

Вкладка принимает любой непустой текст. В демо работают словарь и векторный поиск.
Для выбора языковой моделью задайте в локальном `.env` три переменные из
[`.env.example`](.env.example). `VIBE_LLM_BASE_URL` — корень OpenAI-совместимого API,
`VIBE_LLM_MODEL` — ID модели у провайдера, `VIBE_LLM_API_KEY` — ключ. Для Compose
пересоздайте gateway после настройки. При запуске Go напрямую передайте эти переменные процессу.

При включённой модели gateway отправляет провайдеру текст вайба и до 24 карточек
товаров, которые прошли проверку наличия и явных условий. Цена и остаток в ответе
берутся из каталога. При ошибке или таймауте API ответ формируется локально.

## Git hooks

Fast pre-commit checks via [lefthook](https://github.com/evilmartians/lefthook): run `lefthook install` after clone. Hooks mirror the CI jobs (`go vet`, `web-lint`, `buf lint`) but only on staged files, so backend/frontend devs only pay for their side.

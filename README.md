# alkogoose

## Web frontend

React 19 + Vite SPA in `web/`, served by the gateway from `web/dist`
(see `internal/gateway/static*.go`).

```bash
# dev: gateway on :8080, vite dev with /v1 proxy
go run ./cmd/gateway
cd web && pnpm install --frozen-lockfile && pnpm run dev

# prod: embedweb build (Docker does this automatically)
cd web && pnpm run build
go build -tags embedweb ./...

# or: ALKO_GOOSE_WEB_DIR=web/dist go run ./cmd/gateway
```

Tests: `pnpm run coverage` (vitest, 108 tests), `pnpm run lint`,
`pnpm run typecheck`, `pnpm exec playwright test` (5 e2e specs vs live gateway,
seed admin `admin@alkogoose.local` / `admin123`).

## gRPC ports

See [proto/README.md](proto/README.md): AuthService 9001 … PaymentService 9009. REST BFF: 8080.

## Git hooks

Fast pre-commit checks via [lefthook](https://github.com/evilmartians/lefthook): run `lefthook install` after clone. Hooks mirror the CI jobs (`go vet`, `web-lint`, `buf lint`) but only on staged files, so backend/frontend devs only pay for their side.
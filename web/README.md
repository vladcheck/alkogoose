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

## Слои

- `src/api/` — типизированный fetch-клиент 1:1 со `swagger.yaml`
- `src/auth/` — контекст сессии, guards
- `src/ui/` — токены, компоненты, layout
- `src/test/` — MSW-хендлеры, фабрики

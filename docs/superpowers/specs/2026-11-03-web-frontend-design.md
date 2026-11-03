# Web Frontend Design — «Алкогусь» витрина

**Статус:** approved (user: «давай делай дальше все сам», 2026-11-03).
**Стек (user-approved):** React 19 + Vite 6 + TS strict + React Router 7. Ручной API-клиент (подход A).
**Охват (user-approved):** все 35 операций BFF включая админку. Визуал: тёмная витрина с характером.

## 1. Архитектура

SPA в `web/` (отдельный npm-пакет). Vite 6, React 19, React Router 7, TS strict, Vitest + Testing Library, Playwright e2e.

```
web/
  index.html  package.json  vite.config.ts  vitest.config.ts  playwright.config.ts
  tsconfig.json  eslint.config.js  .nvmrc(22)  README.md
  src/
    main.tsx  App.tsx  router.tsx
    api/        client.ts (fetch-обёртка)  types.ts (1:1 со swagger.yaml)  endpoints.ts
    auth/       session.tsx (контекст)  guards.tsx (RequireAuth/RequireAdmin)  storage.ts
    ui/         tokens.css  components.tsx (Button/Input/Card/Table/Badge/...)  layout.tsx
    routes/
      public/   CatalogPage  ProductPage  VibePage  LoginPage  RegisterPage  NotFoundPage
      private/  CartPage  CheckoutPage  OrdersPage  OrderPage  ProfilePage
      admin/    AdminUsersPage  AdminProductsPage  AdminOrdersPage
    test/       setup.ts  handlers.ts (MSW)  factories.ts
  e2e/  *.spec.ts (Playwright, против живого gateway)
```

Слои: `api/` — типизированный fetch-клиент, имена типов 1:1 со схемами swagger.yaml (Money, Page, User, ProductCard, OrderWithPayment...). `auth/` — контекст сессии: access/refresh в memory + localStorage, авто-refresh при 401 (одна попытка, очередь параллельных запросов), роль из `/v1/me`. `routes/` — страницы по зонам. Состояние сервера — хуки с AbortController, без Redux. Dev-прокси Vite `/v1 → localhost:8080`. Прод: `web/dist` встраивается в Go-бинарь через `embed`, gateway отдаёт статику + SPA-fallback (кроме `/v1/*`).

## 2. Экраны и роуты (все 35 операций)

Публичные: `/` каталог (фильтры kind/brand/price/abv/q, пагинация, карточки → `/product/:id`); `/product/:id` (фото, описание, теги, цена, в корзину, нет в наличии → disabled); `/vibe` (текст + поводы + бюджет + kind-фильтр, выдача со score/reason, «уточнить» = повторный запрос с дополненным текстом, оценка 1-5 требует входа); `/login`, `/register` (email+password≥8, ошибки из бэка inline).

Приватные (RequireAuth): `/cart` (строки, qty +/-, удалить строкой, очистить, итог, к оформлению); `/checkout` (адрес из профиля или новый + слот-селект, создание заказа, оплата provider=stub, редирект на payment_url или сразу статус); `/orders` (список с платёжным статусом, пагинация); `/orders/:id` (позиции, адрес, слот, платёж, отмена если created/payment_pending, оплата если не оплачен); `/me` (ФИО, birthdate, avatar через uploads create→confirm, адреса CRUD, выход).

Админ (RequireAdmin): `/admin/users` (таблица, пагинация, карточка пользователя, смена роли); `/admin/products` (таблица, создание, правка одной формой PATCH, in_stock toggle); `/admin/orders` (поиск по id через список, смена статуса, возврат полный/частичный). Вебхук UI нет (машинная операция, покрыта e2e через curl в CI).

404 — оформленная страница с возвратом в каталог. Все ошибки API — баннер с `message` из `{"code","message"}`, без alert(). Loading — скелетоны карточек/таблиц; empty — иллюстрация-текст + CTA.

## 3. Дизайн-система (см. web/DESIGN.md — источник правды)

Артефакт: ecommerce + settings/admin. Прилагательные: выдержанный, тёмный, точный, характерный, спокойный. Сущность: «тёмная полка, точная цена». Архетип: Sage + Ruler.

Типографика: display Fraunces (Google, OFL) для H1/цен; body Inter Tight? Нет — запрещено Inter-семейство как primary: body — "Source Sans 3" (Google, OFL); mono — "IBM Plex Mono" для артикулов/цен в таблицах. Шкала 1.25, база 16.

Цвет (OKLCH): bg near-black зелёно-чернильный `oklch(0.17 0.02 160)` #1a1f1c; surface `oklch(0.22 0.025 160)`; fg тёплый off-white; accent — янтарный `oklch(0.75 0.15 75)` #d9a441 (виски/выдержка), 60-30-10. Красное вино — второй тёмный тон для hero-полосы. Success/warning/error приглушённые.

Signature move: «ценник-полка» — цена на карточке как гравированный латунный ярлык (моноширинный шрифт, янтарная плашка, скошенный угол через clip-path). Токены в CSS custom properties, `web/src/ui/tokens.css`.

Радиусы: 2px (полки/таблицы) + 10px (карточки). Тень: только defined edge (1px border), без diffuse shadow. Плотность: каталог средний, таблицы плотные с tabular-nums. Motion: ease-out ≤250ms, transform/opacity, reduced-motion → fade swap.

## 4. Состояния и ошибки

Каждая страница: loading (скелетон), empty (текст + CTA), error (баннер + retry), offline (navigator.onLine → плашка). Формы: лейблы всегда видимые, валидация на submit + inline после touch, серверные ошибки под полем. Кнопки: primary (янтарь) / secondary (outline) / danger (возврат, удаление, отмена) / ghost. Фокус: 2px янтарное кольцо. A11y: AA, targets ≥24px (44 в корзине/каталоге), aria-live для тостов корзины/заказа.

## 5. Тестирование

- Unit (Vitest + jsdom): `api/client` (401→refresh→retry, очередь, AbortController, envelope ошибок), `auth/session` (login/logout/refresh/роль, localStorage), `ui` (состояния кнопок/инпутов/таблиц), утилиты (формат цены minor→₽, даты). Цель ≥80% на api+auth+ui.
- Component (Testing Library + MSW): каждая страница — happy path + loading + empty + error + guard-редиректы. MSW-хендлеры повторяют контракт swagger.yaml.
- e2e (Playwright, chromium): против живого gateway (seed) — гость: каталог→карточка→вайб; покупатель: register→cart→checkout→pay→orders→cancel; профиль: адреса+аватар; админ: роли+товар+статус+возврат; auth-guard и admin-guard редиректы. `web/e2e/*.spec.ts`, `playwright.config.ts` с webServer (gateway + vite preview).
- CI: джоба `web` — npm ci, eslint, tsc, vitest --coverage, vite build; джоба `web-e2e` — gateway + `npx playwright test` (debian-контейнер с браузерами). Makefile: `web-install/web-lint/web-test/web-build/web-e2e`, цель `ci` расширена.
- Browser QA (agent-browser, Chromium уже установлен): зональный свип силами сабагентов после готовности: public/private/admin зоны, PASS/FAIL с скриншотами.
- Финальный validation-swarm (Validator/EdgeCases/E2E) по коду фронта + регресс бэка.

## 6. Интеграция с бэком

- Env: `VITE_API_BASE` (default `/v1`, dev-прокси на :8080). Никаких секретов во фронте.
- Gateway: `internal/gateway/static.go` — embed `web/dist`, отдача с fallback на index.html для не-`/v1` путей; ETag/immutable для `/assets/*`. Dockerfile: stage node:22-alpine (build web) → go build → alpine финал.
- Docker-compose: сервис gateway собирается с фронтом; отдельного nginx нет.
- README: корневой дополнить разделом web (запуск, env, тесты).

## Self-review (2026-11-03)

1. Placeholders: нет TBD — версии (Vite 6, React 19, Router 7), пути, порты, имена файлов зафиксированы.
2. Consistency: архитектура §1 ↔ тесты §5 (MSW/Playwright), интеграция §6 ↔ Dockerfile/compose — противоречий нет.
3. Scope: один план, 5 брифов (scaffold, 3 зоны, integrate) — декомпозиция в плане.
4. Ambiguity: «ручной клиент» = типы 1:1 со спекой, fetch; «уточнить вайб» = повторный POST с конкатенацией текста; оплата = stub + показ payment_url. Двусмысленностей не осталось.

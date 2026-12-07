# KR4 facts — интеграция фронтенда с серверным API (ПЗ21 ч.2)

Все ссылки — `файл:строка` от корня репо. Счётчики проверены `rg` 2026-12-07.

## 1. Outline

Предлагаемый план отчёта (каждый раздел отвечает на оценочные вопросы ПЗ21):

1. **Введение** — цель работы: связать React SPA «Алкогусь» с Go-шлюзом по REST `/v1`; состав стенда (compose, 9 миграций, 19 таблиц).
   *(вопрос «выбранные endpoints/методы» — вводный контекст)*
2. **Выбор endpoints и методов** — таблица инвентаризации API: 40 клиентских функций над 32 путями swagger; какие потребляются, какие нет (раздел 2 ниже).
   *(вопрос «какие endpoints и методы использованы»)*
3. **Механика API-клиента** — `createClient`: fetch-обёртка, base URL, Bearer-заголовок, JSON, нормализация ошибок, авто-refresh при 401, загрузка картинок в 3 шага (раздел 3).
   *(вопрос «технологии и инструменты»: fetch, TypeScript-типы 1:1 swagger, Vite-прокси)*
4. **Обработка ответов и ошибок** — нормализация `{code,message}` в `ApiError`, карта код→русский текст, фильтр утечек БД, Banner/Skeleton/role=alert, Sentry+OTel (раздел 4).
   *(вопрос «обработка ответов и ошибок»)*
5. **Состояние и асинхронность** — сессия в localStorage + Context, single-flight refresh, счётчик гонок в vibe, poll оплаты, sessionStorage незавершённого заказа, ShopPickContext (раздел 5).
   *(вопросы «асинхронные операции», «управление состоянием»)*
6. **Безопасность передачи данных** — JWT HS256 (access 15 мин / refresh 7 сут, ротация с family-revocation), Bearer в заголовке, guards на фронте и RequireRole на бэке, HTTPS-поза локального стенда (раздел 7).
   *(вопрос «безопасность данных при передаче»)*
7. **Тестирование** — пирамида: 240 Vitest-тестов в 42 файлах поверх MSW (37 мок-маршрутов), 16 Playwright e2e на живом шлюзе, 251 Go-тест; покрытие в KR3 65,34 %/64,95 % (раздел 6).
   *(вопрос «уровень тестирования и результаты»)*
8. **Производительность** — параллельная загрузка страниц каталога (Promise.all), page_size=20/кап 100, skeleton-плейсхолдеры, фоновой refetch без затирания данных, HNSW-индекс pgvector на бэке (раздел 5.4).
   *(вопрос «производительность»)*
9. **Использованные паттерны** — BFF/thin gateway (ADR-0005), outbox + Kafka-события, transactional stock decrement при оплате без резервирований (ADR-0003), single-flight refresh, race-guard, polling, optimistic-guard корзины, таргет-секция.
   *(вопрос «паттерны»)*
10. **Проблемы интеграции и решения** — 404/405 фолбэк `cart/sync`, конфликт 409 slot_busy/stock_conflict с восстановлением (suggested slot, recreate), расхождение swagger↔фронт, конфликт порта 8081 в compose (раздел 11).
    *(вопрос «ошибки и проблемы при интеграции»)*
11. **Диаграммы** — ER (раздел 8) и сервис/деплой (раздел 9) как приложения.
12. **Выводы**.

## 2. Endpoint inventory

Swagger — авторитетный список: `api/swagger.yaml` (2344 строки, 36 путей с :39, 44 операции); глобальная security `bearerAuth` (`api/swagger.yaml:36-37`, схема http/bearer на :1477-1479).

Фронтенд-обёртки: `web/src/api/endpoints.ts` — 40 экспортированных функций (rg `^export async function` = 40); `endpoints.test.ts:50` «covers all 32 client ops».

| Метод | Путь | Назначение | Вызов на фронте (file:line) | Успех | Ошибка |
|---|---|---|---|---|---|
| POST | /v1/auth/register | регистрация покупателя | endpoints.ts:57; session.tsx:111 (register) | AuthTokens → saveTokens + GET /me | code `email_taken`/`underage` → текст errors.ts:10,14 |
| POST | /v1/auth/login | вход | endpoints.ts:61; session.tsx:104 | AuthTokens | `invalid_credentials` → «Неверный email или пароль» |
| POST | /v1/auth/refresh | ротация refresh | client.ts:76-97 (raw fetch, single-flight) | новая пара токенов → onRefreshed | 401 → onUnauthorized, гость |
| POST | /v1/auth/logout | отзыв refresh | endpoints.ts:72; session.tsx:132 | 204; ошибки игнорируются (session.tsx:135-137) | игнор |
| GET | /v1/me | агрегат user+profile+cart+addresses | endpoints.ts:76; session.tsx:68-76 | MeAggregate (types.ts:102-107), статус admin/user | 401→refresh→retry |
| PATCH | /v1/me | правка профиля | endpoints.ts:80; UserProfilePage.tsx:153 | Profile | friendlyError |
| DELETE | /v1/me | удаление аккаунта | endpoints.ts:84 — **UI не вызывает** | 204 | — |
| POST | /v1/me/addresses | добавить адрес | **функции нет в endpoints.ts** (swagger :261) | — | — |
| DELETE | /v1/me/addresses/{id} | удалить адрес | endpoints.ts:88 — **UI не вызывает** | 204 | — |
| GET | /v1/users/{id} | публичный юзер | endpoints.ts:92 — **UI не вызывает** | UserPublic | — |
| POST | /v1/uploads | создать upload (meta) | endpoints.ts:96; imageUpload.ts:16 | 201 Upload | MIME/размер ловятся до запроса |
| DELETE | /v1/uploads/{id} | отменить upload | endpoints.ts:100; imageUpload.ts:22 (cleanup) | 204 | проглатывается |
| PUT | /v1/uploads/{id}/blob | байты файла | endpoints.ts:104-114; imageUpload.ts:19 | 200 MediaConfirm | throw → cleanup |
| GET | /v1/uploads/{id}/blob | скачать байты | через `<img src>`/photo_urls (ProductPage.tsx:129), не клиент | байты | — |
| POST | /v1/uploads/{id}/confirm | подтвердить media | imageUpload.ts:20 | MediaConfirm | throw → cleanup |
| GET | /v1/catalog | список товаров | endpoints.ts:117; CatalogPage.tsx:31,239 | `{items,page}` | Banner+retry (CatalogPage.tsx:426-428) |
| GET | /v1/catalog/{id} | карточка товара | endpoints.ts:124; ProductPage | ProductDetail | — |
| GET | /v1/shops | список магазинов | endpoints.ts:184; ShopPicker.tsx:5, layout.tsx:41 | `{shops}` | — |
| GET | /v1/cart | корзина | endpoints.ts:144; CartPage.tsx:41 (фолбэк), CatalogPage.tsx:286 | Cart | 404/405-фолбэк CartPage.tsx:34-40 |
| PUT | /v1/cart | заменить линии | endpoints.ts:148; CartPage.tsx:63, CatalogPage.tsx:319, ProductPage.tsx:98 | Cart | 409/422 → «Наличие изменилось» CheckoutPage.tsx:129-134 |
| DELETE | /v1/cart | очистить | endpoints.ts:152; CartPage.tsx:93 | Cart | — |
| POST | /v1/cart/sync | ревалидация по остаткам | endpoints.ts:162; CartPage.tsx:25 | cart+changes → adjusted/dropped | 404/405 → фолбэк getCart (CartPage.tsx:34) |
| PUT | /v1/cart/shop | привязка корзины к магазину | endpoints.ts:195; ShopPickContext.tsx:41, CheckoutPage.tsx:119 | Cart (линии стёрты) | shop_conflict → текст errors.ts:12 |
| POST | /v1/vibe/recommendations | подбор по вайбу | endpoints.ts:199; VibePage.tsx:71 | RecommendResponse (status matched/no_match) | Banner+retry VibePage.tsx:100 |
| POST | /v1/vibe/recommendations/{id}/feedback | оценка рекомендации | endpoints.ts:132 — **UI не вызывает** | 204 | — |
| GET | /v1/vibe/occasions | словарь поводов | endpoints.ts:206 — **UI не вызывает** | `{occasions}` | — |
| POST | /v1/orders | создать заказ | endpoints.ts:210; CheckoutPage.tsx:122 | Order | 409 `slot_busy` → suggested_slot (CheckoutPage.tsx:126-128); 409/422 stock → cartChanged |
| GET | /v1/orders | список заказов | endpoints.ts:214; OrdersPage.tsx:4 | `{orders,page}` | — |
| GET | /v1/orders/{id} | заказ+платёж | endpoints.ts:223; OrderPage.tsx:86, CheckoutPage poll :169 | OrderWithPayment | 404 → Banner |
| POST | /v1/orders/{id}/cancel | отмена | endpoints.ts:227; OrderPage.tsx:155 | Order (статус) | — |
| POST | /v1/orders/{id}/pay | оплата (stub) | endpoints.ts:231; CheckoutPage.tsx:148, OrderPage.tsx:113 | PayResult `payment_url` | 409 stock_conflict → dead lines (OrderPage.tsx:115-119) |
| POST | /v1/orders/{id}/recreate | пересоздать без мёртвых линий | endpoints.ts:239; OrderPage.tsx:172 | новый Order | 409 → dead_lines/suggested_slot |
| POST | /v1/webhooks/payment | webhook провайдера (HMAC) | **не фронтенд** (handlers_webhook.go:15) | ack | 401 подпись |
| GET | /v1/admin/users | юзеры | endpoints.ts:247; AdminUsersPage | `{users,page}` | — |
| GET | /v1/admin/users/{id} | юзер+профиль | endpoints.ts:256; AdminUsersPage | `{user,profile}` | — |
| POST | /v1/admin/users/{id}/roles | сменить роль | endpoints.ts:263; AdminUsersPage | User | — |
| POST | /v1/admin/products | создать товар | endpoints.ts:271; AdminProductsPage.tsx:227 | 201 Product | `bad_request` показывается дословно (errors.ts:43-47) |
| GET | /v1/admin/products | список | endpoints.ts:275; AdminProductsPage | `{products,page}` | — |
| GET | /v1/admin/products/{id} | товар | endpoints.ts:282; AdminProductsPage | Product | — |
| PATCH | /v1/admin/products/{id} | правка | endpoints.ts:286; AdminProductsPage.tsx:168,198 | Product | — |
| GET | /v1/admin/orders | заказы | endpoints.ts:314; AdminOrdersPage | `{orders,page}` | — |
| GET | /v1/admin/orders/{id} | заказ | endpoints.ts:321; AdminOrdersPage | OrderWithPayment | — |
| PATCH | /v1/admin/orders/{id}/status | статус | endpoints.ts:294; AdminOrdersPage | Order | — |
| POST | /v1/admin/orders/{id}/refund | возврат | endpoints.ts:302; AdminOrdersPage | Payment | — |

Бэкенд-маунт: public — server.go:157-171; authn (Bearer) — server.go:181-213; admin (RequireRole admin) — server.go:216-230; 405→JSON — server.go:99-113; прокси-режим longest-prefix — proxy.go:24-54; SPA catch-all — static.go:23-56 (`GET /assets/` immutable 1 год, `/{rest...}` → index.html, `/v1/*` не перекрывается).

## 3. API client mechanics

- Фабрика `createClient(options)` — client.ts:68; интерфейс опций client.ts:14-22: `baseUrl`, `getAccess/getRefresh`, `onUnauthorized`, `onRefreshed`.
- Base URL: `import.meta.env["VITE_API_BASE"] ?? "/v1"` — session.tsx:48 (тот же литерал в private/client.ts:14 и трёх админ-страницах, VibePage.tsx:40, CatalogPage.tsx:16, ProductPage.tsx:13). Vite-прокси dev: `/v1` → `VITE_API_TARGET ?? http://localhost:8080` (vite.config.ts:11-13).
- URL: `buildUrl` нормализует ведущий `/`, query-параметры с фильтром `undefined` и encodeURIComponent (client.ts:38-48).
- Заголовки: `Authorization: Bearer <access>` при наличии токена; `Content-Type: application/json` для JSON-тел, для `raw` — только заданный `contentType` (client.ts:88-96). Опция `credentials` у fetch **не задана** — авторизация только заголовком, cookies не используются.
- Тело: JSON.stringify для `body`, сырой BodyInit для `raw` (client.ts:97-100). Ответ: 204 → `undefined` (client.ts:129); пустой текст → `undefined`; иначе `JSON.parse` (client.ts:131-134). Никакой валидации схемы — типы TS (types.ts, «1:1 с swagger», types.ts:1).
- Ошибки: не-2xx → `parseError` (client.ts:50-66): читает JSON-конверт `{code,message}`, фолбэк `HTTP <status>`; бросает `ApiError` (client.ts:25-33) c `status/code/message/detail` (весь body в detail).
- Таймауты/ретраи: **отсутствуют** — единственный `signal` пробрасывается из opts (client.ts:127), в app-коде AbortController никем не передаётся (rg `AbortController` — только client.ts:9,127); retry ровно один — ветка 401.
- 401-ветка: для путей вне `/auth/` один refresh с single-flight дедупликацией (`refreshPromise`, client.ts:73-97: параллельные 401 ждут один refresh; новый токен persist-ится **до** retry через onRefreshed), затем ровно один повтор исходного запроса (client.ts:143-160); неудачный повтор с 401 → `onUnauthorized` (client.ts:156-159); refresh упал → onUnauthorized + исходная ошибка (client.ts:149-152).
- Инъекция клиента: SessionProvider строит client через useMemo (session.tsx:62-75); приватные страницы — `usePrivateClient` (private/client.ts:10-21); три админ-страницы и публичные страницы строят свои клиенты с той же конфигурацией (AdminOrdersPage.tsx:21 и далее) — 8 мест конструирования клиента (rg `createClient({`).
- Тестовый шов: `setTestClient/getTestClient` (session.tsx:34-43) — MSW-тесты и страницы подставляют клиент на мок-сервер.
- imageUpload (imageUpload.ts:6-25): белый список MIME (jpeg/png/webp/gif/avif, :4), лимит 5 МБ и не 0 байт (:11); цепочка `POST /uploads` → `PUT /uploads/{id}/blob` → `POST /uploads/{id}/confirm`; любой сбой цепочки → `DELETE /uploads/{id}` (компенсация, :22) и rethrow. `IMAGE_UPLOAD_ACCEPT` экспортируется для `<input accept>`.

## 4. Error handling

- `errors.ts`: GENERIC_ERROR («Что-то пошло не так…», :4), NETWORK_ERROR (:5); карта `FRIENDLY_BY_CODE` из 13 серверных кодов → русский текст (:8-23) — slot_busy, stock_conflict, insufficient_stock, out_of_stock, no_shop, shop_conflict, underage, invalid_credentials, unauthorized, email_taken, forbidden, not_found, validation.
- `LEAK_RE` (:25-27) — регэксп утечек (ERROR:, SQLSTATE, relation ", goroutine и т.п.): такое сообщение никогда не показывается дословно, только GENERIC.
- `friendlyError` (:36-62): маппинг по code; `bad_request` с внятным текстом показывается дословно, если не пустой/не `HTTP ddd`/не утечка (:43-49); 401→«Сессия истекла. Войдите снова.»; 403/404 → карта; TypeError → NETWORK_ERROR (разрыв соединения).
- surfaced в UI: Banner tone="error" с onRetry (OrderPage.tsx:201, VibePage.tsx:100, CatalogPage.tsx:426-428), `role="alert"` для ошибок форм (VibePage.tsx:96), Skeleton при загрузке (CheckoutPage.tsx:83), фоновой refetch не затирает хорошие данные ошибкой (CatalogPage.tsx:246).
- Спец-разбор конфликтов: `extractStockConflict` — 409, dead lines из `detail.lines/items/product_ids` (OrderPage.tsx:28-53); `extractSuggestedSlot` — `detail.suggested_slot` (OrderPage.tsx:56); 409 slot_busy при создании заказа показывает блок с предложенным слотом вместо общего баннера (CheckoutPage.tsx:126-128).
- Телеметрия: OTel JS (otel.ts:1-17, ticket #71) — initFromConfig до первого рендера (main.tsx:28), конфиг с `GET /telemetry-config`, W3C traceparent на same-origin /v1 fetch, OTLP/HTTP → `/v1/traces`; деградация — тихо без телеметрии. Sentry errors-only (sentry.ts:8-30, ticket #72): init только при DSN `https://`, tracesSampleRate 0 (трейсинг у OTel), environment из Vite MODE. React 19 хуки root (main.tsx:39-49) + AppErrorBoundary (errorBoundary.tsx:15-32) с Banner-фолбэком и reload-ом; дедупликация событий через SDK Dedupe. События API-ошибок в Sentry **не отправляются** (только render-crashes) — rg `captureException|withScope` в web/src: нет.

## 5. State management

- Библиотек управления состоянием нет (React Query/Redux/Zustand отсутствуют в package.json:16-38) — plain React Context + hooks.
- Сессия: SessionProvider (session.tsx:50-161). Токены в `localStorage["alkogoose.session.v1"]` (storage.ts:6), и access и refresh (storage.ts:30-33); loadTokens валидирует JSON (:10-28). Статусы `loading|guest|user|admin` (:22). Бутстрап: есть токены → GET /me → статус admin/user (session.tsx:96-104). login/register: saveTokens + applyMe (:106-121). logout: POST /auth/logout c refresh, ошибки игнор, clearTokens (:129-142).
- Выбранный магазин: ShopPickProvider (ShopPickContext.tsx:29-113); снимок в `localStorage["alkogoose.picked-shop.v1"]` (pickedShop.ts:6); applyPick: PUT /cart/shop → savePickedShop → refreshMe (best-effort) (:38-62); непустая корзина + другой магазин → экран подтверждения, подтвердить = стереть корзину и перепривязать (:64-77).
- Корзина: серверная (carts/cart_items), на клиенте — локальный кэш в state страниц + `refreshMe` после записи (CatalogPage.tsx:324); количества в каталоге подгружаются getCart на маунте (CatalogPage.tsx:286-289).
- Асинхронные паттерны:
  - single-flight refresh — client.ts:73-97 (см. раздел 3);
  - счётчик гонок вместо AbortController в VibePage (`request.current`, submit :60-81: инкремент на каждый сабмит и на ввод текста во время загрузки :93-96, результат применяется только если `current === request.current`);
  - polling оплаты: последовательная рекурсия 3 попытки с интервалом 1000 мс (`Promise.withResolvers` sleep) — CheckoutPage.tsx:164-186, OrderPage.tsx:130-150;
  - незавершённый заказ в `sessionStorage["checkout:pending-order-id"]` (CheckoutPage.tsx:29,40,123) — защита от дубля при перезагрузке;
  - флаги busy/loading/paying на всех мутациях (CartPage.tsx:61-70, OrderPage.tsx:109-127, ShopPickContext.tsx:39-61);
  - optimistic-обновлений нет — все записи подтверждаются ответом сервера; отмена заказа локально патчит статус из ответа (OrderPage.tsx:155-158).

## 6. Testing

- Юнит/интеграционные (Vitest 5.1.2, jsdom, isolate:false, setup src/test/setup.ts — vitest.config.ts:6-14; покрытие включает только `src/api/**`, `src/auth/**`, `src/ui/**` — vitest.config.ts:13): **240** вхождений `it(`/`test(` в **42** файла `*.test.*` под web/src (rg `\b(it|test)\(`). Топ: CatalogPage.test.tsx — 32, CheckoutPage.test.tsx — 17, layout.test.tsx — 16, UserProfilePage.test.tsx — 16. Отдельный сторибук-ран `vitest.storybook.config.ts` (`pnpm test:stories`), 23 `*.stories.tsx`.
- MSW 3.x: 37 мок-маршрутов `http.*("/v1/...")` в web/src/test/handlers.ts:130-366 (все /v1-эндпоинты кроме /telemetry-config и webhook); stateful-сервер (defaultState handlers.ts:113-127: buyer+admin, 1 товар, 1 заказ, 3 магазина); `resetServerState` после каждого теста (setup.ts:34-39); `onUnhandledFrame:"error"`.
- Контракт-тест: endpoints.test.ts:50 «covers all 32 client ops against MSW fixtures»; client.test.ts покрывает Bearer+JSON (:16), error-конверт (:29), 204 (:45), single-flight refresh+retry (:50), onUnauthorized (:82), AbortSignal (:111).
- E2E Playwright 1.65.1: 7 файлов, **16** `test()` сценариев (web/e2e): guest.spec.ts:3 (каталог/фильтры/товар/vibe/логин), guards.spec.ts:3 (редирект /cart→/login?next, buyer на /admin → /?notice=forbidden, мусорный токен → логин), buyer.spec.ts:30 (регистрация→vibe→корзина→пикер→checkout→создание→оплата→навигация на /orders/:id), admin.spec.ts:30 (смена роли+откат, создание+правка товара, статус заказа→delivering→delivered→refund), profile.spec.ts:3,33 (сохранение профиля+аватара, мобильная ширина), telemetry.spec.ts:23,58,86,101 (traceparent на /v1 fetch, сломанный otlp/app жив, недоступный config route, фейковый DSN — SDK шлёт envelope), vibe.spec.ts:35-213 (клавиатура, aria live, 4 «live»-теста против реального сервера при VIBE_E2E_LIVE=1). webServer конфига поднимает `go run ./cmd/gateway` на 127.0.0.1:18180 с сгенерированными seed-паролями (playwright.config.ts:12-36,52-66).
- Бэкенд: 76 файлов `*_test.go`, **251** `func Test` в internal+cmd (rg); gateway — 155 тест-функций в 44 файлах, включая cartsync_test.go (cart/sync), cartshop_test.go, ordershop_test.go, orderrecreate_test.go, handlers_auth_test.go.

## 7. Security

- JWT: access HS256 stateless, TTL 15 мин; refresh TTL 168 ч (jwt.go:31-34, «brief-mandated»); claims `sub, roles, exp, jti` (jwt.go:37-42); refresh single-use с family revocation — повторное использование старого refresh отзывает семью (jwt.go:46-53, auth_test.go:76-97). Проверка на каждом сервисе тем же JWT_SECRET (ADR-0005:53-55).
- Фронт: access+refresh в localStorage (storage.ts:6-33) — уязвим к XSS, компенсация — фильтр утечек и error boundary; токены никогда не в URL.
- 401-флоу: авто-refresh + один retry (client.ts:143-160), исчерпан → clearTokens + статус guest (session.tsx:66-73); guards.tsx:7-31: RequireAuth — гость → `/login?next=`, RequireAdmin — не admin → `/?notice=forbidden`; роуты обёрнуты router.tsx:56-76.
- Бэкенд: RequireAuth читает Bearer (middleware.go:22-40), admin-маршруты RequireRole(AdminRole) (server.go:217); webhook — HMAC-SHA256 подпись, сравнение hmac.Equal (handlers_webhook.go:54-60); admin-фолбэк 404 JSON (server.go:231-233).
- Compose задаёт `JWT_SECRET` всем сервисам, включая gateway (`${JWT_SECRET:?set JWT_SECRET in .env}` — docker-compose.yml:94,119,143,171,218); по ADR-0005 проверку access-токенов ведут сами сервисы общим секретом, gateway-прокси токены не подписывает и не проверяет (auth.NewManager("") в прокси-режиме, комментарий коммита 68ac26e; runtime-поведение шлюза не проверялось).
- HTTPS: локальный стенд — чистый HTTP (compose публикует 8080/8082-8084/5433/9094/18081/6006/8081(swagger) без TLS, docker-compose.yml); TLS-терминация отсутствует; Sentry DSN требует https (sentry.ts:22); OTel-коллектор CORS для `http://localhost:8080` (docker-compose.yml:227-229).

## 8. DB diagram spec

Миграции goose: 0001_init, 0002_uploads_blob, 0003_shops_stock, 0004_cart_shop, 0005_kafka_audit, 0006_event_outbox, 0007_product_embeddings, 0008_product_kinds, 0009_product_strength (db/migrations/). Итог: **19 таблиц** (16 после 0003, как в КР3; +event_audit, +event_outbox, +product_embeddings).

Сущности и ключи:
- **users** (0001:8-14): id UUID PK, email TEXT UNIQUE + uniq index `lower(email)` (0002:29-31), password_hash, role CHECK buyer|admin, created_at.
- **profiles** (0001:16-22): user_id UUID PK/FK→users CASCADE; + age_verified BOOLEAN, avatar_url TEXT (0002:15-19); full_name, birthdate, avatar_media_id, updated_at. 1:1 к users.
- **addresses** (0001:24-33): id UUID PK, user_id FK→users CASCADE, label/line/city/postal_code, is_default. 1:N.
- **media** (0001:35-44): id UUID PK, owner_user_id FK→users ON DELETE SET NULL, content_type, size_bytes, status pending|confirmed, created_at; + bytes BYTEA (0002:9-11); object_key больше не UNIQUE (0002:33-35). 1:N к users.
- **products** (0001:46-63): id UUID PK, sku UNIQUE, name, description, kind (CHECK расширен 0008: шесть видов → 16: wine,beer,spirits,liqueur,champagne,cider,whiskey,vodka,cognac,rum,gin,tequila,vermouth,sake,mead,bitter), brand, abv_bp, volume_ml, vintage_year, price_minor, currency, in_stock, + photo_urls TEXT[] (0002:21-24), + abv_mode text CHECK unknown|exact|max и non_alcoholic boolean с CHECK-инвариантами (0009:8-15), timestamps. 1:N ни к чему сверху.
- **product_tags** (0001:65-69): PK (product_id,tag), FK→products CASCADE.
- **product_photos** (0001:71-76): PK (product_id,media_id), FK→products CASCADE, FK→media CASCADE, position. N:M products↔media.
- **occasions** (0001:78-81): slug PK, title. Справочник; связь с products логическая (proto `suggest`), FK нет.
- **carts** (0001:83-86): user_id UUID PK/FK→users CASCADE (PK = 1:1), + shop_id FK→shops NULLABLE (0004:9-11). Смена магазина стирает линии на уровне store, не FK (0004:4-6).
- **cart_items** (0001:88-94): PK (cart_user_id, product_id), FK→carts CASCADE, FK→products (без CASCADE), qty CHECK>0, unit_price_minor.
- **orders** (0001:96-107): id UUID PK, user_id FK→users (FK **удалён** 0002:26-28 — заказы переживают удаление юзера), status CHECK (0001 семь статусов; 0004:13-16 добавляет `unpayable`), address_line, slot, total_minor, currency, created_at; + shop_id FK→shops NULLABLE (0003:27-28).
- **order_items** (0001:109-116): PK (order_id, product_id), FK→orders CASCADE, FK→products, name/qty/unit_price_minor — снапшот.
- **payments** (0001:118-128): id UUID PK, order_id UNIQUE FK→orders (1:1), amount_minor, status pending|succeeded|failed|refunded|partially_refunded, provider, provider_payment_id, idempotency_key UNIQUE.
- **recommendation_feedback** (0001:130-137): id PK, request_id TEXT, product_id FK→products, user_id FK→users SET NULL, rating 1..5.
- **shops** (0003:15-21): id UUID PK (фиксированные засеянные UUID Тверская/Север/Юг, 0003:34-38), name, address_line, city, position. 3 строки.
- **product_stock** (0003:23-28): PK (product_id, shop_id), оба FK CASCADE, qty CHECK>=0. N:M products↔shops (остатки).
- **event_audit** (0005:14-24): id BIGSERIAL PK, topic, partition, "offset", event CHECK order.created|paid|cancelled, order_id UUID (без FK), occurred_at, data JSONB, received_at, UNIQUE(topic,partition,"offset") — идемпотентность консюмера.
- **event_outbox** (0006:14-21): id BIGSERIAL PK, order_id, event CHECK (те же 3), payload JSONB, created_at, published_at NULL + частичный индекс по неопубликованным (:24-25).
- **product_embeddings** (0007:17-21): product_id UUID PK/FK→products CASCADE, embedding vector(384) NOT NULL (pgvector, EXTENSION vector :15), updated_at; HNSW cosine index m=16, ef_construction=64 (:23-25). 1:1 к products.

Связи для диаграммы (кардинальность): users 1—0..1 profiles; users 1—N addresses; users 1—N media (SET NULL); users 1—1 carts; carts 1—N cart_items; products 1—N cart_items; users 1—N orders (FK удалён — пунктиром, «историческая»); orders 1—N order_items; products 1—N order_items; orders 1—1 payments; products N—M product_tags (тэг-строки); products N—M media через product_photos; products N—M shops через product_stock; shops 1—N orders (shop_id nullable); shops 1—1 carts (carts.shop_id); products 1—0..1 product_embeddings; occasions ~ N products (без FK, пунктир); orders 1—N event_outbox/event_audit (без FK, пунктир).

schema.md покрывает 0001+0007 (db/schema.md:8-23,38); **не отражает**: shops/product_stock/orders.shop_id (0003), carts.shop_id/unpayable (0004), event_audit (0005), event_outbox (0006), abv_mode/non_alcoholic (0009) — брать из миграций выше.

## 9. Service diagram spec

Компоненты (docker-compose.yml; профиль `frontend` = приложение, `obs` = наблюдаемость, `tei` = опциональный embedding-сервис; db/kafka — базовые):

| Сервис | Образ/сборка | Порт хоста | Healthcheck | Зависимости (depends_on) |
|---|---|---|---|---|
| db | pgvector/pgvector:0.8.1-pg16 (:8) | 5433→5432 | pg_isready 5s/3s/10 (:17-21) | — |
| kafka | apache/kafka:3.9.0 KRaft (:26) | 9094→9094 | kafka-topics --list 10s/5s/12, start 30s (:47-52) | — |
| tei | hf text-embeddings-inference cpu-1.7.1 (:59-64), модель paraphrase-multilingual-MiniLM-L12-v2 (384 dim) — **профиль `tei` (опционален, docker-compose.yml:58)** | 18081→80 (:63) | curl /health 10s/5s/30 (:66-70) | — |
| migrate | build . (oneshot) | — | — | db healthy (:79) |
| identity | /app/bin/identity | — (только внутри сети, контейнер :8081; с хоста — alt-ports 28081) | wget /telemetry-config 5s/3s/10 (:100-103) | migrate completed (:90) |
| catalog | /app/bin/catalog | 8082→8082 | wget /telemetry-config (:124) | migrate (:113) + kafka healthy (:115) |
| orders | /app/bin/orders | 8083→8083 | wget /telemetry-config (:149) | migrate (:137) + kafka healthy (:139) |
| vibe | /app/bin/vibe | 8084→8084 | wget /telemetry-config (:180) | migrate (:162) + kafka (:164) + tei healthy (**required: false**, :165-167) |
| audit | /app/bin/audit (консюмер, без HTTP) | — | — | migrate (:191) + kafka (:193) |
| gateway | тонкий BFF, SPA embed + прокси /v1 (:201-203) | **8080→8080** | — (нет healthcheck) | identity/catalog/orders/vibe healthy (:208-216); env: JWT_SECRET обязателен (:218), IDENTITY_URL и прочие upstream (:219-222) |
| storybook | node:26-alpine, pnpm storybook dev | 6006→6006 | — | — |
| swagger | swaggerapi/swagger-ui:v5.29.0 (:249-257) | **8081→8080** (:257) | — | — |
| otel-collector (obs) | otelcol 0.166.0 | 4318→4318 (SPA CORS) | нет (scratch) | — |
| tempo/prometheus/loki/grafana/alloy + postgres-exporter/kafka-exporter (obs) | grafana/prom ecosystem; grafana на **3300**→3000 (:324,328) | 4318, 3300 | prometheus wget /-/healthy; loki -health; grafana /api/health | grafana←prometheus healthy, tempo started (:338-341) |

Рёбра:
- Браузер → gateway :8080 HTTP (SPA-статика + REST `/v1/*`, Bearer JWT).
- gateway → identity :8081 / catalog :8082 / orders :8083 / vibe :8084 — HTTP reverse-proxy longest-prefix (proxy.go:24-54; env IDENTITY_URL и прочие upstream — docker-compose.yml:218-222, main.go:319-322; proxy включается наличием IDENTITY_URL main.go:46-48).
- Каждый Go-сервис → db :5432 (внутри сети) SQL/Postgres (PGHOST=db); схема у каждого своя (ADR-0005 таблица).
- catalog/orders/vibe ↔ kafka :9092 (внутренний listener; наружу 9094) — топики alkogoose.orders (outbox relay → audit), alkogoose.catalog (product.created/updated → vibe переиндексация) (ADR-0005:41-46).
- vibe → tei :80 HTTP (VIBE_TEI_URL — docker-compose.yml:174); зависимость необязательна (`required: false`, :165-167) — без TEI vibe деградирует в словарный режим.
- SPA → otel-collector :4318 (публичный URL http://localhost:4318 из /telemetry-config, docker-compose.yml:228-230) OTLP/HTTP трейсы; ошибки → Sentry SaaS по DSN (:234).
- storybook :6006 и swagger :8081 — инструменты, ни с чем не связаны (volume с web/ и api/swagger.yaml).
- Альт-порты 28080-28084: docker-compose.alt-ports.yml (:8-20), `make split-up-alt`.

Цепочка cart→order→payment (всё через gateway :8080):
1. PUT /v1/cart/shop (привязка магазина) → orders-service.
2. GET /v1/cart, PUT /v1/cart (линии) → orders.
3. POST /v1/orders {slot} → orders: строка orders + order_items + event_outbox(order.created) в одной транзакции (0006:3-8).
4. POST /v1/orders/{id}/pay {provider:"stub"} → orders: payments (pending) → MarkPaymentSucceeded — атомарный декремент product_stock, при нехватке 409 stock_conflict и статус unpayable (handlers_orders.go:236-243); успех → payment succeeded + event_outbox(order.paid) + payment_url.
5. POST /v1/webhooks/payment (HMAC) — альтернативное подтверждение для реального провайдера (handlers_webhook.go:15).
6. outbox relay → Kafka alkogoose.orders → audit-консюмер → event_audit (0005:3-9, 0006:3-8).
7. Событие order.paid → order.delivering/delivered через PATCH /v1/admin/orders/{id}/status (админ).

## 10. Reusable from KR3

Из docs/pdf-reports/Отчет_КР3_Алкогусь_итоговый.pdf (текст извлечён pdftotext):
- 203 товара и 16 таблиц после 3 миграций (стр. 43, 163-164, 214) — **устарело частично**: таблиц теперь 19 (9 миграций, раздел 8), 203 товара в стенде не перепроверялось.
- Таблица портов (стр. 109-141): db 5433, gateway 8080, storybook 6006, swagger 8081 — порты db/gateway/storybook актуальны; swagger 8081 тоже актуален (конфликт порта 8081 устранён в 68ac26e — identity убран с хоста, см. раздел 11 п.1).
- Vitest: 193 теста в 34 файлах, 66,42 с, покрытие операторов 65,34 %, строк 64,95 %, lint/typecheck 0 (стр. 377-382) — числа тестов устарели (теперь 240/42), методика пересчёта покрытия воспроизводима.
- Оплата — заглушка stub, без платёжного провайдера (стр. 372) — актуально (handlers_orders.go:236-241).
- Catalog HTTP 200, page.total 203, «16 таблиц public», gateway listening :8080 (стр. 197-214, 494) — приёмка-чеклист воспроизводим; total перепроверить на стенде.
- Цитаты источников (PostgreSQL, Docker, React и т.д. — стр. 460-470) переиспользуемы.

## 11. Mismatches and gaps

1. **Конфликт порта 8081 — обнаружен и устранён (68ac26e «fix(compose): unblock split-stack deploy»)**: было — identity публиковал «8081:8081» и swagger «8081:8080», оба в профиле frontend → столкновение на хосте. Теперь identity не объявляет host-ports вовсе (docker-compose.yml:84-91, доступен только внутри сети как http://identity:8081; шлюз достаёт его через IDENTITY_URL — :219), единственный издатель хост-порта 8081 — swagger («8081:8080», :257). Прямое наблюдение сервисов с хоста — через alt-ports overlay 28081 (docker-compose.alt-ports.yml:9-11, комментарий коммита). Попутно в том же коммите: tei вынесен в отдельный профиль `tei` (docker-compose.yml:58), зависимость vibe→tei стала необязательной (`service_healthy, required: false`, :165-167), gateway получил обязательный `JWT_SECRET` env (:218). **Док-дрейф**: комментарий шлюза «No DATABASE_URL/JWT_SECRET: it neither stores nor signs» (:202-203) противоречит compose, который теперь JWT_SECRET шлюзу передаёт; runtime-поведение (что шлюз делает с секретом) не проверялось.
2. **Swagger-пути, не потребляемые UI**: POST /v1/me/addresses (обёртки нет вовсе в endpoints.ts), DELETE /v1/me/addresses/{id} и GET /v1/users/{id}, DELETE /v1/me, POST /v1/vibe/recommendations/{id}/feedback, GET /v1/vibe/occasions — функции есть, вызывающих нет (rg по web/src вне тестов: 0 вызовов). Адресный UI вырезан при переходе на самовывоз (CheckoutPage.tsx:34-37 «no address step»).
3. **cart/sync вне swagger-обещаний фронтенда**: endpoints.ts:133-141 прямо говорит «Throws 404/405 when the backend has no such endpoint — callers fall back» — фронт совместим с бэкендом без этого эндпоинта (CartPage.tsx:34-40); в текущем swagger путь есть (:669).
4. **AbortSignal поддержан, не используется**: client.ts:9,127 — ни один вызов в app-коде не передаёт signal (rg AbortController — 0 в web/src); гонки гасятся счётчиком (VibePage.tsx:60-81).
5. **Таймаутов и ретраев нет**: в client.ts нет AbortSignal.timeout/fetch-таймаута; единственный повтор — 401-refresh. Медленный/зависший API держит страницу в loading бесконечно.
6. **Типы без рантайм-валидации**: types.ts — только TS-интерфейсы («1:1 с swagger», types.ts:1), JSON.parse без проверки (кроме isRecord в конкретных местах) — расхождение сервера с контрактом проявится как undefined в UI.
7. **Фото товаров идут вне API-клиента**: GET /v1/uploads/{id}/blob потребляется как `<img src>` через photo_urls (ProductPage.tsx:129, AdminProductsPage.tsx:156) — нет Bearer/обработки ошибок для этих запросов (админ-загруженные фото доступны без авторизации, GET blob в public-маршрутах server.go:212).
8. **8 мест конструирования ApiClient** (session.tsx:62, private/client.ts:12, CatalogPage.tsx:16, ProductPage.tsx:13, VibePage.tsx:40, AdminOrdersPage.tsx:21, AdminProductsPage.tsx:28, AdminUsersPage.tsx:26) — дублирование конфигурации; часть клиентов (публичные страницы, админки) не имеют onUnauthorized → при истёкшем токене их 401 обрабатывается только refresh-веткой без сброса сессии [INFERENCE из отсутствия опции в этих вызовах].
9. **Покрытие Vitest ограничено** api/auth/ui (vitest.config.ts:13) — routes/** (страницы) не входят в coverage-отчёт, хотя тесты страниц есть.
10. **Ошибки API не отправляются в Sentry** — Sentry получает только render-crash (main.tsx:39-49, errorBoundary.tsx); сетевые/4xx/5xx диалога с телеметрией не имеют (rg captureException в web/src — 0).
11. **e2e vibe live-тесты пропускаются без VIBE_E2E_LIVE=1** (vibe.spec.ts:94) — в дефолтном прогоне 4 из 16 сценариев не выполняются.
12. **KR3-числа устарели**: 16 таблиц → 19; 193 теста → 240; конфликт порта 8081 устранён в 68ac26e (см. п.1).

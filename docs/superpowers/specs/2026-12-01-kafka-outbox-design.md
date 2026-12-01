# Kafka outbox design (scope B)

## Intent

Довести Kafka-скелет (`internal/events/*`, топик `alkogoose.orders`,
consumer `gateway-audit` → `event_audit`) до рабочих событий без потерь.
Сейчас продюсер никуда не подключён: `cmd/gateway/main.go` создаёт
`events.Publisher`, но `Server` (`internal/gateway/server.go`) его не получает,
вызовов `Publish` в хендлерах нет (проверено через `ast-index usages` — 0).
HTTP-путь после изменения не должен ждать брокера: запись события и мутация
заказа — одна PG-транзакция, доставка в Kafka — фоновый релей.

## Constraints

- Отдельная ветка `feat/kafka-outbox`, база — скелет-коммит `feat(events)`.
- `go test -race ./...` зелен после каждой таски.
- Consumer/audit/`db/migrations/0005_kafka_audit.sql` не трогаем.
- Admin-переходы (`handleAdminOrderStatus`, `handleAdminRefund`) молчат (YAGNI).
- Memory-store паритет: in-mem outbox с той же семантикой (dev/e2e без DSN).
- Код/комменты — English, доки — Russian (repo convention).

## Success

- 5 publish-точек текут в `event_audit` через outbox+relay (create/pay/cancel/
  recreate/webhook-успех).
- Брокер недоступен → HTTP 201/200 как раньше, `event_outbox` растёт,
  после подъёма брокера audit догоняет (`published_at IS NULL` → 0).
- `e2e`: compose-прогон (register→cart→checkout→pay→cancel) зелен,
  `kafka-console-consumer` показывает события, `event_audit` — 5 строк.

## Architecture & components

1. **DDL `db/migrations/0006_event_outbox.sql`** (новая, goose Up/Down):
   `event_outbox(id BIGSERIAL PK, order_id UUID NOT NULL, event TEXT NOT NULL
   CHECK (3 типа), payload JSONB NOT NULL, created_at TIMESTAMPTZ DEFAULT now(),
   published_at TIMESTAMPTZ NULL)`, индекс `WHERE published_at IS NULL`
   `(id)` для poll'а. CHECK повторяет `0005` (те же 3 типа).
2. **Store-расширение** (`internal/store/postgres.go`, паритет
   `internal/store/memory.go`): `CreateOrderFromCart`, pay-путь
   (`CreatePayment`+`MarkPaymentSucceeded`), `CancelOrder`, `RecreateOrder`,
   webhook-путь пишут outbox-строку в той же транзакции/под тем же мьютексом,
   что мутацию заказа. Новый метод интерфейса `Store`:
   `ClaimOutboxBatch(limit int) []OutboxRecord` + `MarkOutboxPublished(ids)`.
3. **Релей `internal/events/relay.go`** (новый): цикл
   poll (`ClaimOutboxBatch`) → `Publish` → `MarkOutboxPublished`;
   пауза с экспоненциальным backoff + jitter при пустом батче/ошибке;
   `PublishBestEffort`-семантика инвертирована: ошибка publish = строка
   остаётся (`published_at` NULL), ретрай позже. Остановка по `ctx.Done()`.
4. **Wiring `cmd/gateway/main.go`**: старт релея рядом с consumer-горутиной
   (тот же `ctx`, свой лог-префикс `events-relay:`); релей работает и в
   memory-режиме (без брокеров — с `NoopPublisher`, строки помечаются сразу,
   чтобы outbox не рос в dev).

## Data flow

- **Happy:** `POST /v1/orders` → store-tx (order + outbox `created`) → 201
  сразу → релей poll → `Publish(key=order_id)` → `MarkOutboxPublished` →
  consumer `gateway-audit` → `event_audit`. HTTP-путь брокера не касается.
- **Broker-down:** publish в релее падает → строка ждёт; HTTP по-прежнему
  201/200; consumer простаивает на fetch; после подъёма — догон по `id`.
- **Crash между:** commit tx пережил рестарт (строка в PG) → релей после
  рестарта публикует; дубль publish возможен → схлопывается только на
  offset-уровне (см. YAGNI: бизнес-дедупа нет, в audit может быть 2 строки
  одного `paid` — приемлемо для scope B).

## Contract (5 точек, формат Data v1)

Все payloads: `{event, order_id, occurred_at, data:{v:"1", ...}}`.
Ключ Kafka-сообщения = `order_id` (порядок внутри заказа).

| Хендлер | Файл | Event | `data` |
|---|---|---|---|
| `handleOrderCreate` | `internal/gateway/handlers_orders.go:63` | `order.created` | `v, total_minor, shop_id, slot` |
| `handleOrderPay` успех | `handlers_orders.go:167` | `order.paid` | `v, total_minor, payment_id` |
| `handleOrderCancel` | `handlers_orders.go:149` | `order.cancelled` | `v` |
| `handleOrderRecreate` | `handlers_orders.go:232` | `order.created` | `v, total_minor, shop_id, slot, prev_order_id` |
| `handleWebhook` успех | `handlers_webhook.go:57` | `order.paid` | `v, payment_id, provider` |

Admin (`handlers_admin.go:177-248`) — без событий. `Data` без `v` от старых
версий consumer принимает (поле optional).

## Error handling

- Релей: ошибка `Publish` → без `Mark`, backoff `200ms*2^n` (cap 30s) + jitter
  ±20%; ошибка `Claim/Mark` (PG down) → тот же backoff, без потери строк.
- Poison невозможен на проде: `Validate()` до записи в outbox; битая строка
  в outbox (только ручная правка) — лог + пропуск с пометкой `skipped`
  (решить на имплементации: отдельная колонка или `published_at=now()`
  + лог; дефолт — пометка временем + `log.Printf`).
- Consumer без изменений: insert-error → без коммита (редиливери), poison →
  лог+commit (существующее поведение `consumer.go:91-118`).

## Testing

- **Unit** (`go test -race ./...`, без брокера): assert'ы на outbox-строки
  (без stub-publisher — inline-publish в scope B нет):
  `internal/gateway/order_events_test.go` — `TestOrderCreateWritesOutbox`,
  `TestOrderPayWritesOutbox`, `TestOrderCancelWritesOutbox`,
  `TestOrderRecreateWritesOutboxWithPrevID`, `TestWebhookSuccessWritesOutbox`,
  `TestStoreFailureWritesNoOutbox` (отказ store → ни заказа, ни outbox-строки).
  `internal/events/relay_test.go` — `TestRelayPublishesAndMarks`,
  `TestRelayKeepsFailedUnpublished`, `TestRelaySkipsInvalidPayload`.
- **Integration** (`//go:build integration`, testcontainers: pg:16 + redpanda):
  `internal/events/outbox_integration_test.go` —
  `TestOutboxE2E_OrderToAudit` (HTTP→outbox→relay→kafka→consumer→audit),
  `TestBrokerDownThenUp_NoLoss` (стоп редпанды → заказы 201, outbox растёт →
  старт → `published_at IS NULL` = 0, audit полон).
  Гонять: `go test -tags integration ./internal/events/ -run Outbox -count=1`.
- **e2e compose:** живой стенд (`db`, `kafka`, `gateway`): buyer-сценарий
  покрывает все 5 точек (checkout→created, pay→paid, cancel→cancelled,
  recreate→created с prev_order_id, webhook→paid) →
  `kafka-console-consumer --topic alkogoose.orders --from-beginning`
  (события с ключом=order_id) + `SELECT FROM event_audit` (все события
  сценария) + рестарт consumer (count не меняется) + стоп kafka (HTTP 201,
  outbox растёт). Скрипт — новым файлом, прод-код не правим.

## Build order (таски крупно; детальный план — отдельно)

1. `0006_event_outbox` + `Store` outbox-методы (pg + memory).
2. Store-tx: 5 точек пишут outbox (без publish в хендлерах).
3. `relay.go` + wiring в `main.go` (+ unit-тесты релея).
4. Gateway-тесты на outbox-строки (6 кейсов из Testing/Unit).
5. Integration (build tag) + e2e compose-прогон, отчёт.

## YAGNI (не делаем в scope B)

- DLQ / счётчики ретраев consumer'а.
- Новые типы событий (`order.refunded`, `order.status_changed`); admin молчит.
- Бизнес-дедуп `(event,order_id)` — только offset-идемпотентность `0005`.
- Метрики/prom (`produced/consumed/lag`), дашборды.
- Партиции > 1 (остаётся 1, `EnsureTopic(...,1,1)`).
- Schema-registry; payload — голый JSON с `data.v`.

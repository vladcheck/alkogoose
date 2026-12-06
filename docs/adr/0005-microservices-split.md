# ADR-0005: Разрез монолита на сервисы

- Статус: принято
- Дата: 2026-12-07
- Контекст: PR #85, защита проекта

## Контекст

Gateway — единый Go-процесс: API, заказы, вайб, SPA. Kafka уже несёт
события заказов (outbox relay + audit consumer), но оба конца живут в одном
процессе, что выглядит странно (см. docs/presentation, слайд 6).
Нужно разнести концы по процессам, не сломав три бизнес-флоу:
покупка, вайб-подбор, админка.

## Решение

Шесть процессов, один образ, фаза 1 — общая Postgres, владение таблицами
логическое (каждый сервис ходит только в свои таблицы):

| Процесс | Порт | Маршруты | Таблицы |
|---|---|---|---|
| gateway (тонкий BFF) | 8080 | SPA static, /telemetry-config, прокси /v1/* | — |
| identity-service | 8081 | /v1/auth/*, /v1/me*, /v1/users/{id}, /v1/admin/users* | users, profiles, addresses |
| catalog-service | 8082 | /v1/catalog*, /v1/shops, /v1/uploads*, /v1/admin/products* | products, product_tags, product_vectors*, shops, stock, uploads |
| order-service | 8083 | /v1/cart*, /v1/orders*, /v1/webhooks/payment, /v1/admin/orders* | carts, orders, order_items, payments, event_outbox |
| vibe-service | 8084 | /v1/vibe/* | occasions, feedback (+чтение products/stock/vectors) |
| audit-service | — | нет HTTP, только консюмер | event_audit |

\* product_vectors пишет vibe (переиндексация), читает vibe; catalog о
векторах не знает — он лишь сообщает о создании/изменении товара.

Синхронных межсервисных вызовов в фазе 1 нет: каждый сервис открывает свой
пул к общей Postgres. JWT access-токены stateless (HMAC) — каждый сервис
проверяет их сам тем же JWT_SECRET; refresh-ротация живёт только в identity.
Gateway в прокси-режиме — глупый reverse proxy с longest-prefix match,
пути /v1/* не меняются, фронт не трогаем.

Gateway умеет два режима: если задан IDENTITY_URL — прокси; иначе собранный
монолит (dev, `make dev`, e2e, memory-режим без Postgres).

## События Kafka

| Топик | Пишет | События | Читает |
|---|---|---|---|
| alkogoose.orders | order-service (outbox relay, at-least-once) | order.created/paid/cancelled | audit-service → event_audit |
| alkogoose.catalog | catalog-service (best-effort после коммита) | product.created/updated | vibe-service (группа vibe-indexer) → переиндексация векторов |

Пропуск catalog-события не ломает подбор: vibe при старте делает backfill
(EnsureVibeIndexed), дальше работает словарный скоринг.

## Последствия

Плюсы: концы Kafka в разных процессах; vibe и audit деплоятся и падают
независимо; границы владения данными зафиксированы и проверяются код-ревью.
Минусы: локальный запуск — compose вместо одного процесса; общая база
означает, что нарушение границ компилируется (лечится фазой 2).

Фаза 2 (не в этом ADR): физический распил базы по сервисам, сага
order.paid → catalog decrement с компенсацией (домен уже умеет unpayable),
синхронные чтения stock/vibe через HTTP catalog-service.

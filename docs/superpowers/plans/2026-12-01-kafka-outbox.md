# Kafka outbox Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Wire the five order transitions to Kafka without loss via a transactional outbox and a background relay.

**Architecture:** Store mutations and outbox inserts share one Postgres transaction (one mutex section in memory); a new `events.RunRelay` loop claims unpublished rows, publishes them keyed by `order_id`, and marks them published, so the HTTP path never touches the broker. Consumer and audit stay untouched.

**Tech Stack:** Go 1.27, `segmentio/kafka-go` (existing), Postgres 16 + goose, testcontainers-go + redpanda (integration tests only, new test-only deps).

**Spec:** `docs/superpowers/specs/2026-12-01-kafka-outbox-design.md`

## Global Constraints

- Отдельная ветка `feat/kafka-outbox`, база — скелет-коммит `feat(events)`.
- `go test -race ./...` зелен после каждой таски.
- Consumer/audit/`db/migrations/0005_kafka_audit.sql` не трогаем.
- Admin-переходы (`handleAdminOrderStatus`, `handleAdminRefund`) молчат (YAGNI).
- Memory-store паритет: in-mem outbox с той же семантикой (dev/e2e без DSN).
- Код/комменты — English, доки — Russian (repo convention).

## Review Focus

1. Crash between relay `Publish` and `MarkOutboxPublished` → the row is published twice; audit may hold two `paid` rows for one order and that must stay harmless (no state derived from audit). Test in Task 4: `TestRelayRepublishesUnmarkedAfterRestart`.
2. Empty outbox → the relay must idle with backoff, never hot-spin the DB. Test in Task 4: `TestRelayBacksOffOnEmpty`.
3. Double pay (user retries, stub provider) → HTTP 200 both times; at most one extra `paid` outbox row, audit tolerates it. Test in Task 3: `TestDoublePayOutboxBounded`.
4. Claim order → the relay must publish in `id` order so per-order sequence survives restarts. Test in Task 2: `TestOutboxClaimOrdersById`.
5. Memory/dev mode (`DATABASE_URL` empty, `NoopPublisher`) → relay marks rows immediately, outbox never grows, HTTP stays 201/200. Test in Task 4: `TestMemoryModeDrainsOutbox`.

## File Structure

- Create: `db/migrations/0006_event_outbox.sql` — outbox table; goose Up/Down; same 3-event CHECK as `0005`.
- Modify: `internal/store/store.go` — add `OutboxRecord` + `ClaimOutboxBatch`/`MarkOutboxPublished` to `Store`; the record (outbox row) is store's responsibility.
- Modify: `internal/store/postgres.go` — SQL impls + outbox inserts inside `createOrderTx` and the pay/cancel/recreate paths (one tx each); imports `internal/events` for the `OrderEvent` contract type (new edge store→events, no cycle: events never imports store).
- Modify: `internal/store/memory.go` — same semantics under the store mutex.
- Create: `internal/events/relay.go` — `OutboxSource` (narrow 2-method interface over `store.OutboxRecord`) + `RunRelay`; imports `internal/store` for the record type only.
- Modify: `cmd/gateway/main.go` — start the relay goroutine next to the consumer (`events-relay:` log prefix); `st` (embeds `store.Store`) satisfies `OutboxSource`.
- Test: `internal/store/outbox_test.go` (memory + migration-text), `internal/store/outbox_pg_test.go` (live-PG via existing `newTestPostgres(t)` harness, skips without DB), `internal/gateway/order_events_test.go`, `internal/events/relay_test.go`, `internal/events/outbox_integration_test.go` (`//go:build integration`).
- Create: `scripts/kafka-outbox-e2e.sh` — compose e2e scenario (new file only, no prod code).

### Task 1: DDL 0006 + migration text test

**Files:**
- Create: `db/migrations/0006_event_outbox.sql`
- Test: `internal/store/outbox_test.go` (migration-text test only this task)

**Interfaces:**
- Consumes: goose `+goose Up/Down` convention from `0005_kafka_audit.sql`.
- Produces: table `event_outbox` for Task 2 (`id BIGSERIAL PK, order_id UUID NOT NULL, event TEXT NOT NULL, payload JSONB NOT NULL, created_at TIMESTAMPTZ DEFAULT now(), published_at TIMESTAMPTZ NULL`; `CHECK (event IN ('order.created','order.paid','order.cancelled'))`; partial index `WHERE published_at IS NULL (id)`).

- [ ] **Step 1: Write the failing test** `TestMigrationCreatesOutbox` in `internal/store/outbox_test.go` (package `store_test`, same shape as `TestMigrationEnforcesIdempotencyKey` in `internal/events/audit_test.go`): read `../../db/migrations/0006_event_outbox.sql`, assert it contains `event_outbox`, `published_at`, `CHECK`, `order.created`, `+goose Up`, `+goose Down`, and the partial index `WHERE published_at IS NULL`.
- [ ] **Step 2: Run it to fail**

Run: `go test -race ./internal/store/ -run TestMigrationCreatesOutbox -count=1`
Expected: FAIL (file does not exist).
- [ ] **Step 3: Implement** `db/migrations/0006_event_outbox.sql` with Up (CREATE TABLE + CHECK + `CREATE INDEX event_outbox_unpublished_idx ON event_outbox (id) WHERE published_at IS NULL`) and Down (`DROP TABLE IF EXISTS event_outbox`).
- [ ] **Step 4: Run green**

Run: `go test -race ./... -count=1`
Expected: PASS (migration auto-applies on live-PG runs; text test passes everywhere).
- [ ] **Step 5: Commit**

```bash
git add db/migrations/0006_event_outbox.sql internal/store/outbox_test.go
git commit -m "feat(store): add event outbox table migration"
```

### Task 2: Outbox persistence API (record + interface + both backends)

**Files:**
- Modify: `internal/store/store.go` (record + 2 interface methods)
- Modify: `internal/store/postgres.go` (SQL impls)
- Modify: `internal/store/memory.go` (mutex impl)
- Test: `internal/store/outbox_test.go` (append), `internal/store/outbox_pg_test.go` (new)

**Interfaces:**
- Consumes: `event_outbox` table from Task 1.
- Produces (for Tasks 3–4):
```go
// internal/store/store.go
type OutboxRecord struct {
    ID        int64
    OrderID   string
    Event     string
    Payload   []byte // marshalled events.OrderEvent JSON
    CreatedAt time.Time
}
// on Store:
ClaimOutboxBatch(ctx context.Context, limit int) ([]OutboxRecord, error)
MarkOutboxPublished(ctx context.Context, ids []int64) error
```
Claim returns unpublished rows ordered by `id ASC`; Mark sets `published_at=now()`.

- [ ] **Step 1: Write failing tests**
  - `TestMemoryOutboxClaimMark` (`outbox_test.go`): seed 3 rows via a Memory store, `ClaimOutboxBatch(ctx, 2)` → 2 rows `ID=[1,2]`; `MarkOutboxPublished(ctx, [1,2])`; next claim → 1 row `ID=[3]`; empty ids → nil error. (Rows are seeded through real transitions in Task 3; here seed via the unexported helper the impl adds — test and impl agree on one helper name, e.g. `appendOutbox`.)
  - `TestOutboxClaimOrdersById` (Review Focus 4, same file): claim with `limit=1` three times → IDs strictly increasing.
  - `TestPostgresOutboxClaimMark` (`outbox_pg_test.go`, package `store_test`, via `newTestPostgres(t)`): same assertions against Postgres.
- [ ] **Step 2: Run to fail**

Run: `go test -race ./internal/store/ -run 'TestMemoryOutbox|TestOutboxClaimOrdersById' -count=1`
Expected: FAIL (no `OutboxRecord`/methods yet; pg test file may not compile either — same failure is fine).
- [ ] **Step 3: Implement** the record + interface in `store.go`; Postgres: `SELECT id, order_id, event, payload, created_at FROM event_outbox WHERE published_at IS NULL ORDER BY id ASC LIMIT $1` and `UPDATE event_outbox SET published_at=now() WHERE id = ANY($1)`; Memory: slice + mutex, `nextOutboxID` counter starting at 1. No `FOR UPDATE`/locking hints (single relay, YAGNI).
- [ ] **Step 4: Run green**

Run: `go test -race ./... -count=1`
Expected: PASS (pg test runs against live DB where available, skips otherwise — same as existing `*_pg_test.go`).
- [ ] **Step 5: Commit**

```bash
git add internal/store/store.go internal/store/postgres.go internal/store/memory.go internal/store/outbox_test.go internal/store/outbox_pg_test.go
git commit -m "feat(store): add outbox claim/mark on both backends"
```

### Task 3: Five transitions write outbox rows (+ gateway asserts)

**Files:**
- Modify: `internal/store/postgres.go` (`createOrderTx`, pay path, `CancelOrder`, `RecreateOrder`)
- Modify: `internal/store/memory.go` (`createOrderLocked`, same four paths)
- Test: `internal/gateway/order_events_test.go` (new, package `gateway`)

**Interfaces:**
- Consumes: `ClaimOutboxBatch`/`MarkOutboxPublished` from Task 2 (tests read rows via `ClaimOutboxBatch`).
- Produces: after every successful store mutation, one outbox row (a retried pay may write a second `paid` row for the same order — bounded by TestDoublePayOutboxBounded, tolerated downstream); payload is `events.OrderEvent` JSON with spec Data keys (`v:"1"`, `total_minor` as decimal string, `shop_id`, `slot`, `prev_order_id`, `payment_id`, `provider`). Webhook success flows through the same store pay path, so it emits `order.paid` with no handler change.

- [ ] **Step 1: Write failing tests** in `internal/gateway/order_events_test.go` (setup: `newTestServer()`, register buyer, pick shop, fill cart — same pattern as `stock_pay_test.go`):
```go
func TestOrderCreateWritesOutbox(t *testing.T) {
    s := newTestServer()
    tok := registerToken(t, s, "outbox-create@x.t")
    // pick shop + PUT /v1/cart with W-1 x2 (price 1000) ... then:
    rec := doReq(t, s, "POST", "/v1/orders", tok, map[string]string{"slot": "10:00-12:00"})
    if rec.Code != http.StatusCreated { t.Fatalf("code=%d body=%s", rec.Code, rec.Body.String()) }
    rows, err := s.Store.ClaimOutboxBatch(context.Background(), 10)
    if err != nil || len(rows) != 1 { t.Fatalf("outbox rows=%d err=%v", len(rows), err) }
    var ev events.OrderEvent
    if err := json.Unmarshal(rows[0].Payload, &ev); err != nil { t.Fatal(err) }
    if ev.Event != events.EventOrderCreated { t.Fatalf("event=%q", ev.Event) }
    if ev.Data["v"] != "1" || ev.Data["total_minor"] != "2000" { t.Fatalf("data=%v", ev.Data) }
    if ev.Data["shop_id"] == "" || ev.Data["slot"] == "" { t.Fatalf("data=%v", ev.Data) }
}
```
Same shape for `TestOrderPayWritesOutbox` (`order.paid`, `payment_id` non-empty, `total_minor` set), `TestOrderCancelWritesOutbox` (`order.cancelled`), `TestOrderRecreateWritesOutboxWithPrevID` (pay fails on stock race → recreate → `order.created` with `prev_order_id` equal to the conflicted order id), `TestWebhookSuccessWritesOutbox` (HMAC-SHA256 over raw body with secret `whsecret`, header `X-Signature`, `{"provider":"stub","payload":{"order_id":...,"status":"succeeded"}}` → 200 + one `order.paid` row with `provider:"stub"`), `TestStoreFailureWritesNoOutbox` (empty-cart checkout → 422 + zero outbox rows), `TestDoublePayOutboxBounded` (Review Focus 3: pay twice → 200 both times, outbox rows for the order ≤ 2).
- [ ] **Step 2: Run to fail**

Run: `go test -race ./internal/gateway/ -run 'TestOrder.*WritesOutbox|TestWebhookSuccessWritesOutbox|TestStoreFailureWritesNoOutbox|TestDoublePayOutboxBounded' -count=1`
Expected: FAIL (zero outbox rows).
- [ ] **Step 3: Implement** outbox inserts: Postgres — `INSERT INTO event_outbox (order_id, event, payload)` inside the same tx as each mutation (`createOrderTx`, pay `MarkPaymentSucceeded` tx, cancel, recreate); payload built as `events.OrderEvent{Event:..., OrderID: o.ID, OccurredAt: time.Now().UTC(), Data: map[string]string{...}}` marshalled with `encoding/json`. Memory — same under the store mutex. No handler changes (webhook reuses the pay path). store imports `internal/events` for the contract type only.
- [ ] **Step 4: Run green**

Run: `go test -race ./... -count=1`
Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/store/postgres.go internal/store/memory.go internal/gateway/order_events_test.go
git commit -m "feat(store): record order transitions in outbox"
```

### Task 4: Relay + main wiring (+ relay unit tests)

**Files:**
- Create: `internal/events/relay.go`
- Modify: `cmd/gateway/main.go` (start relay goroutine)
- Test: `internal/events/relay_test.go` (new, package `events`, fake `OutboxSource` like existing `scriptReader`/`memoryAuditRepo` pattern)

**Interfaces:**
- Consumes: `store.OutboxRecord` + `Publisher` (existing); `OutboxSource` satisfied by `*store.Postgres`/`*store.Memory` (methods from Task 2); `st seeder` in `main.go` embeds `store.Store`, so it satisfies `OutboxSource` directly.
- Produces (for Task 5):
```go
// internal/events/relay.go
type OutboxSource interface {
    ClaimOutboxBatch(ctx context.Context, limit int) ([]store.OutboxRecord, error)
    MarkOutboxPublished(ctx context.Context, ids []int64) error
}
func RunRelay(ctx context.Context, src OutboxSource, pub Publisher, logger *log.Logger) error
```
Loop: claim (batch 100) → for each row unmarshal payload to `OrderEvent`, `Publish` (key comes from `Publish` itself = `order_id`), collect ids → `MarkOutboxPublished`; publish error → keep row, backoff; empty batch → backoff; backoff `200ms*2^n` cap 30s ±20% jitter; `ctx` done → nil. Invalid payload (unmarshal/Validate fails) → log + mark published (skip, never loop — spec Error handling).

- [ ] **Step 1: Write failing tests** (`relay_test.go`, fake source + `NoopPublisher`/error-publisher/script publisher):
  - `TestRelayPublishesAndMarks`: 2 rows → both published (payloads match), source marked `[1 2]`, relay exits nil on `ctx` cancel.
  - `TestRelayKeepsFailedUnpublished`: publisher always errors → rows never marked; relay still exits nil on cancel.
  - `TestRelaySkipsInvalidPayload`: row with `{bogus` payload → marked published, no publish call, loop continues to next row.
  - `TestRelayRepublishesUnmarkedAfterRestart` (Review Focus 1): publisher succeeds but source fails `Mark` once → same row returned on next claim → published twice; test asserts exactly 2 publishes then success.
  - `TestRelayBacksOffOnEmpty` (Review Focus 2): source always empty, run 300ms, cancel → nil error and source call count bounded (e.g. ≤ 20, proving backoff vs hot-spin).
  - `TestMemoryModeDrainsOutbox` (Review Focus 5): `store.NewMemory()` + `NoopPublisher` + relay 500ms → `ClaimOutboxBatch` returns empty (rows marked, outbox does not grow).
- [ ] **Step 2: Run to fail**

Run: `go test -race ./internal/events/ -run TestRelay -count=1`
Expected: FAIL (`RunRelay` undefined).
- [ ] **Step 3: Implement** `RunRelay` in `internal/events/relay.go` per the interface above (only choice left to implementer: `time.Timer` + jitter via `math/rand`); wire in `main.go` next to the consumer goroutine with `log.New(os.Stderr, "events-relay: ", ...)`; relay runs in both postgres and memory modes (with `NoopPublisher` when brokers are empty, rows still get marked).
- [ ] **Step 4: Run green**

Run: `go test -race ./... -count=1`
Expected: PASS.
- [ ] **Step 5: Commit**

```bash
git add internal/events/relay.go internal/events/relay_test.go cmd/gateway/main.go
git commit -m "feat(events): add outbox relay and wire it in gateway"
```

### Task 5: Integration (build tag) + e2e compose + report

**Files:**
- Create: `internal/events/outbox_integration_test.go` (`//go:build integration`)
- Create: `scripts/kafka-outbox-e2e.sh`
- Modify: `go.mod`/`go.sum` (testcontainers deps, only if the run needs them)

**Interfaces:**
- Consumes: everything from Tasks 1–4; existing compose services `db`/`kafka`/`gateway`.
- Produces: green build-tagged suite + runnable e2e script whose output is the report (PASS/FAIL per scenario).

- [ ] **Step 1: Write the integration test and the e2e script**
  - `TestOutboxE2E_OrderToAudit`: testcontainers pg:16 (apply migrations via `db.MigrateUp`) + redpanda; real `KafkaPublisher` → real `RunRelay` → real `RunConsumer` into `event_audit`; drive via `store.Postgres` transitions (create→pay→cancel); assert 3 audit rows with matching `order_id`s and `published_at IS NULL` = 0.
  - `TestBrokerDownThenUp_NoLoss`: stop redpanda container → transitions still succeed (store-level, no error) → outbox unpublished count grows → restart → relay drains → audit complete.
  - `scripts/kafka-outbox-e2e.sh`: `docker compose up -d db kafka gateway`; buyer flow via curl covering all 5 points; `kafka-console-consumer --topic alkogoose.orders --from-beginning` shows keyed events; `SELECT count(*) FROM event_audit` matches; consumer restart → count unchanged; `docker stop` kafka → HTTP still 201; prints `PASS:`/`FAIL:` per check, exit code accordingly.
- [ ] **Step 2: Run and fix from evidence**

Run: `go test -tags integration ./internal/events/ -run Outbox -count=1`
Expected first run: FAIL or PASS — either way the output is evidence; fix only what it names (no speculative hardening), then re-run.
Run: `./scripts/kafka-outbox-e2e.sh`
Expected: all `PASS:` lines.
- [ ] **Step 3: Run the full gate green**

Run: `go test -race ./... -count=1`
Expected: PASS (integration file excluded by default — no build tag — so the default gate is unaffected).
- [ ] **Step 4: Commit**

```bash
git add internal/events/outbox_integration_test.go scripts/kafka-outbox-e2e.sh go.mod go.sum
git commit -m "test(events): add outbox integration and compose e2e"
```

## Self-review

1. **Spec coverage:** Intent (5 points flow, HTTP decoupled) → Tasks 3–4; Constraints (branch/tests-untouched/admin-silence/memory-parity/lang) → Global Constraints + Task 2/3 memory impls, no admin test asserts events; Success (audit rows, broker-down, e2e) → Tasks 4–5; Architecture 1–4 → Tasks 1/2/4 respectively; Data flow happy/down/crash → Tasks 4 (relay retry) + 5 (down test); Contract table → Task 3 asserts with exact keys; Error handling backoff/poison/consumer-untouched → Task 4 tests + no consumer files in any Files list; Testing unit/integration/e2e → Tasks 3/4/5; Build order 1–5 → Tasks 1–5 (Tasks 3–4 swap spec items 2↔3 adjacency so gateway asserts ship with the code they pin — TDD). YAGNI list → no task touches DLQ/new types/dedup/metrics/partitions/registry. Gap found: spec Success mentions the old `register→cart→checkout→pay→cancel` line alongside 5 events — plan's e2e covers all 5 points explicitly, no fix needed in plan.
2. **Step scan:** fixed two transcript risks while writing — Task 3 keeps one canonical test body, the other five by name+delta (payload keys table in Interfaces carries the values); Task 4 leaves jitter source (`math/rand`) to the implementer with bounds pinned. No `TBD`/vague lines; each step yields one reasonable thing.
3. **Type consistency:** `OutboxRecord` fields (`ID int64`, `Payload []byte`) identical in Tasks 2–4; `OutboxSource` (Task 4) references `store.OutboxRecord` from Task 2; `RunRelay(ctx, src, pub, logger)` signature stable across Task 4 steps and Task 5 usage; `ClaimOutboxBatch(ctx, limit)` / `MarkOutboxPublished(ctx, ids)` names match everywhere.
4. **Review Focus:** five spec-silent failure modes listed, each with an owning task + named test (restart-republish → T4, hot-spin → T4, double-pay bound → T3, claim order → T2, memory-mode drain → T4). No empty section.
5. **Proportion:** plan ≈ 1.7× spec length; code blocks are one canonical test + signatures + SQL shapes only, everything else is names/asserts/commands. Acceptable — bodies stay with the implementer.

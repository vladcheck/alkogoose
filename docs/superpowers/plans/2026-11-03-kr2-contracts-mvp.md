# KR2 Contracts + MVP Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build KR2 deliverable for «Алкогусь»: DB schema, gRPC+REST contracts, JWT CRUD MVP, CI/CD.

**Architecture:** 9 gRPC domain services (ports 9001-9009) behind a REST BFF gateway (:8080, 35 ops). Postgres 16 schema. MVP implements auth+CRUD vertical slice against contracts.

**Tech Stack:** Go 1.25, gRPC 1.75, protobuf 1.36.8, buf 1.75, OpenAPI 3.0.3, Postgres 16, golangci-lint, redocly 2.73, openapi-spec-validator.

**Spec:** /Users/d.d.lyapunov/Downloads/СПО_КР1.pdf, /Users/d.d.lyapunov/Downloads/spo_kr2_draft 6.pdf, slide (DB schema + API contract, CRUD+JWT, CI/CD).

## Global Constraints

- Module `github.com/vladcheck/alkogoose`, Go >= 1.24.
- Proto in `proto/<domain>/v1/`, generated Go in `gen/go/` COMMITTED to repo.
- REST spec at `api/swagger.yaml`, OpenAPI 3.0.3, exactly 35 operations in 12 groups.
- gRPC: exactly 9 services, 43 RPC, ports 9001-9009 per spec table.
- Every RPC has `// Flow:` comment naming REST ops, or `// internal-only:`.
- Client never sends/receives server data: no user_id in REST bodies, prices from snapshots, sums from orders.
- age_verified computed from birthdate (18+), no setter RPC/REST.
- Buf package `alkogoose.<domain>.v1`, go_package `github.com/vladcheck/alkogoose/gen/go/<domain>/v1`.
- Migrations `db/migrations/*.up.sql` + `*.down.sql`, Postgres 16.
- TDD for all Go code; Conventional Commits; no AI attribution in commits.

## Review Focus

- ValidateToken RPC reachable from gateway middleware but never exposed as REST route.
- PUT /v1/cart replacement diffs against current cart (add/update/remove) — no per-item endpoints.
- Expired/invalid JWT returns 401 JSON error, never 500 or empty body.
- Migration up+down round-trip leaves empty schema (CI verifies).
- buf generate output committed and byte-identical to regeneration (CI verifies via git diff).

---

### Task A: gRPC proto contracts + gen/go

**Files:**

- Create: `buf.yaml`, `buf.gen.yaml`, `proto/common/v1/common.proto`, `proto/auth/v1/auth.proto`, `proto/profile/v1/profile.proto`, `proto/media/v1/media.proto`, `proto/product/v1/product.proto`, `proto/catalog/v1/catalog.proto`, `proto/cart/v1/cart.proto`, `proto/vibe/v1/vibe.proto`, `proto/order/v1/order.proto`, `proto/payment/v1/payment.proto`, `gen/go/**` (via buf generate, committed).

**Interfaces:**

- Consumes: go.mod (grpc 1.75, protobuf 1.36.8).
- Produces: `gen/go/<domain>/v1/*.pb.go` packages imported by Slice E.

- [ ] **Step 1: Write proto files per spec table (9 services, 43 RPC, exact method names).**
- [ ] **Step 2: Run `buf lint` — Expected: clean, zero warnings.**
- [ ] **Step 3: Run `buf generate` — Expected: gen/go populated.**
- [ ] **Step 4: Run `go build ./... && go vet ./...` — Expected: PASS.**
- [ ] **Step 5: Commit** `git add proto buf.yaml buf.gen.yaml gen && git commit -m "feat(contracts): add grpc proto for 9 domain services"`

### Task B: OpenAPI 3.0.3 spec (35 ops)

**Files:**

- Create: `api/swagger.yaml`.

**Interfaces:**

- Consumes: Task A Flow comments (REST paths), Task C table names.
- Produces: REST contract consumed by Slice E.

- [ ] **Step 1: Write spec with exact 35 operations in 12 groups (auth, me, users, uploads, catalog, cart, vibe, orders, webhooks, admin-users, admin-catalog, admin-orders).**
- [ ] **Step 2: Run `python3 -c "from openapi_spec_validator import validate; ..."` — Expected: OK.**
- [ ] **Step 3: Run `redocly lint api/swagger.yaml` — Expected: <=1 warning (license URL).**
- [ ] **Step 4: Verify op count: `grep -c` paths match 35.**
- [ ] **Step 5: Commit** `git commit -m "feat(contracts): add openapi spec with 35 operations"`

### Task C: DB schema + migrations + compose

**Files:**

- Create: `db/migrations/0001_init.up.sql`, `0001_init.down.sql`, `db/schema.md`, `docker-compose.yml`.

**Interfaces:**

- Consumes: entity fields inferred from Tasks A/B briefs.
- Produces: Postgres schema consumed by Slice E.

- [ ] **Step 1: Write ER + migrations (users, profiles, addresses, media, products, prices, tags, carts, cart_items, orders, order_items, payments, occasions, recommendations).**
- [ ] **Step 2: Verify up+down round-trip on Postgres (docker or local) — Expected: empty schema after down.**
- [ ] **Step 3: Commit** `git commit -m "feat(db): add postgres schema and migrations"`

### Task D: CI/CD + lint configs + Makefile

**Files:**

- Create: `.github/workflows/ci.yml`, `.golangci.yml`, `.redocly.yaml`, `Makefile`, `buf.yaml` (if Task A hasn't — coordinate: Task D owns CI wiring only, Task A owns buf.yaml content).

**Interfaces:**

- Consumes: all paths from Tasks A-C.
- Produces: green CI pipeline.

- [ ] **Step 1: Write ci.yml jobs: buf-lint, proto-gen-check, openapi-lint, go-build-vet, golangci-lint, go-test, migrate-check.**
- [ ] **Step 2: Write Makefile targets mirroring CI.**
- [ ] **Step 3: Validate YAML syntax + dry-run each command locally.**
- [ ] **Step 4: Commit** `git commit -m "ci: add lint and test pipeline"`

### Task E: Go MVP (JWT auth + CRUD BFF)

**Files:**

- Create: `internal/auth/*.go`, `internal/store/*.go`, `internal/gateway/*.go`, `cmd/gateway/main.go`, tests `*_test.go`.

**Interfaces:**

- Consumes: Tasks A-D outputs.
- Produces: working MVP on :8080.

- [ ] **Step 1 (TDD): Write failing tests for auth (register/login/refresh/logout/JWT middleware).**
- [ ] **Step 2: Implement minimal auth to green.**
- [ ] **Step 3 (TDD): Write failing tests for catalog/cart/orders CRUD.**
- [ ] **Step 4: Implement gateway handlers to green.**
- [ ] **Step 5: Run `go test ./...` + smoke `go run ./cmd/gateway` — Expected: all PASS, server responds.**
- [ ] **Step 6: Commit** `git commit -m "feat(mvp): add jwt auth and crud bff"`

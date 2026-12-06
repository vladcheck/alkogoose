# ADR-0004: Observability Pipeline

- **Status:** Proposed (design approved 2026-12-06; implementation pending)
- **Date:** 2026-12-06

## Context

The stack has no observability today: gateway logs are stdlib `log` to
stderr (~12 call sites in `cmd/gateway/main.go`,
`internal/store/postgres_cart.go`, `events-relay:`/`events-consumer:`
prefixes), there is no `/metrics` endpoint, no request-log middleware, and
OTel packages appear in `go.mod` only as indirect testcontainers deps. The
web SPA (`web/src/main.tsx`) has no error boundary and no Sentry/OTel
dependencies. The repo has zero CORS configuration anywhere — the gateway is
a deliberate same-origin BFF serving the embedded SPA.

Decisions below were settled in a design interview; constraints: local dev
now (OrbStack, 16 GB host) with prod-portable choices, and this machine's
port 3000 belongs to another project's Grafana.

## Decision

Dual-tenant telemetry, Grafana as the single self-hosted view:

- **Frontend, errors:** Sentry SaaS via `@sentry/react`, DSN in `.env`.
  The original plan's edge "Sentry SDK → OTel Collector" is not a real
  pipeline (Sentry SDKs ship to Sentry's ingest only) — hence the split.
- **Frontend, traces:** OTel JS SDK (fetch/XHR instrumentation, W3C
  traceparent) → collector OTLP/HTTP on :4318, exposed with CORS for
  `http://localhost:8080`. SPA and gateway share `trace_id` via same-origin
  fetch — one waterfall in Tempo across browser→gateway→db.
- **Backend:** gateway exports OTel traces + metrics (otelhttp middleware +
  Go runtime) over one OTLP channel to the collector. Prometheus scrapes
  the collector's metrics endpoint (no Mimir — single-node scale).
- **Logs:** full `slog` JSON migration with request-log middleware and
  `trace_id` on every line; Grafana Alloy (mounts docker.sock) ships all
  container logs → Loki. No in-process OTLP log shipping (lost on crash).
- **Collector in the middle** (backend and browser OTLP): one ingest point,
  place for sampling/redaction later; extra hop accepted by choice.
- **DSN delivery:** no separate BFF service. The gateway already is the
  BFF; a split is unjustified for observability and would reintroduce CORS.
  A new runtime route `GET /telemetry-config` serves
  `{sentryDsn, otlpEndpoint, sampleRate}` from env — one image, no rebuild
  per environment.
- **Compose:** everything self-hosted sits in a new `obs` profile (off by
  default, like `frontend`). Services: otel-collector (:4318 exposed),
  Tempo, Loki, Prometheus (all internal), Grafana on :3300 (admin password
  from `.env`), Alloy. Starter dashboards provisioned: gateway RED by
  route, Kafka lag with relay-soft-fail vs consumer-fatal split
  (`cmd/gateway/main.go:132-160`), Postgres, TEI.
- **Graceful degradation:** gateway exporters buffer/retry; nothing
  `depends_on` the obs stack — telemetry being down never breaks the app.
- **Conventions:** env vars are `SCREAMING_SNAKE_CASE`, documented in
  `.env.example` and the Dockerfile header (the env doc of record).

## Consequences

- Web stack is bleeding-edge (React 19, Vite 8, TS 7, Node 26): verify
  Sentry/OTel JS peer ranges against current docs before pinning.
- The embedded SPA means the frontend bundle is rebuilt with the image;
  sample rate defaults to 100% (dev), session replay off.
- Loki gets structured logs only after the slog migration lands — shipping
  raw stderr first would double the migration cost later.
- Implementation scope when started: compose + configs, this ADR, gateway
  wiring, SPA wiring, then end-to-end verification (shared trace_id in
  Tempo, trace-correlated logs in Loki, RED in Prometheus, Sentry error
  received).

# AlkoGoose services (ADR-0005): one image, one binary per service.
# Default CMD runs the gateway; compose overrides per service.
#
# Env:
#   PORT            listen port (defaults: gateway 8080, identity 8081, catalog 8082, orders 8083, vibe 8084)
#   JWT_SECRET      HS256 signing secret (required; ALLOW_INSECURE_DEV=1 permits dev default)
#   WEBHOOK_SECRET  HMAC secret for POST /v1/webhooks/payment (orders only)
#   DATABASE_URL    empty = in-memory store; set = durable Postgres store
#   SEED_ADMIN              0 disables dev seed users (default 1)
#   SEED_ADMIN_PASSWORD / SEED_BUYER_PASSWORD  dev seed passwords (see .env.example)
#   KAFKA_BROKERS / KAFKA_TOPIC / KAFKA_CATALOG_TOPIC / KAFKA_GROUP_ID  event backbone (ADR-0005)
#   IDENTITY_URL / CATALOG_URL / ORDERS_URL / VIBE_URL  upstream services; IDENTITY_URL set = gateway proxy mode
#   OTEL_EXPORTER_OTLP_ENDPOINT  OTLP/HTTP base URL for traces+metrics; empty = telemetry off (default)
#   OTEL_SAMPLE_RATE             head-sampling ratio (default 1.0)
#   OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC  browser-reachable collector URL served via GET /telemetry-config (default http://localhost:4318)
#   SENTRY_DSN                   Sentry SaaS DSN served via GET /telemetry-config; empty = frontend error reporting off (default)

FROM node:26-alpine AS webbuild
WORKDIR /web
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN npm install -g pnpm@12.23.0 && pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm run build

FROM golang:1.27-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=webbuild /web/dist ./internal/gateway/dist
RUN CGO_ENABLED=0 go build -o /app/bin/ ./cmd/identity ./cmd/catalog ./cmd/orders ./cmd/vibe ./cmd/audit ./cmd/migrate ./cmd/vibe-reindex
RUN CGO_ENABLED=0 go build -tags embedweb -o /app/bin/gateway ./cmd/gateway
FROM alpine:3.25
COPY --from=build /app/bin /app/bin
EXPOSE 8080-8084
CMD ["/app/bin/gateway"]

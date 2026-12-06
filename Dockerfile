# AlkoGoose BFF gateway.
#
# Env:
#   PORT            listen port (default 8080)
#   JWT_SECRET      HS256 signing secret (required; ALLOW_INSECURE_DEV=1 permits dev default)
#   WEBHOOK_SECRET  HMAC secret for POST /v1/webhooks/payment
#   DATABASE_URL    empty = in-memory store; set = durable Postgres store (migrations auto-apply on boot)
#   SEED_ADMIN              0 disables dev seed users (default 1)
#   SEED_ADMIN_PASSWORD / SEED_BUYER_PASSWORD  dev seed passwords (see .env.example)
#   OTEL_EXPORTER_OTLP_ENDPOINT  OTLP/HTTP base URL for traces+metrics; empty = telemetry off (default)
#   OTEL_SAMPLE_RATE             head-sampling ratio, parentbased_traceidratio (default 1.0)
#   OTEL_EXPORTER_OTLP_ENDPOINT_PUBLIC  browser-reachable collector URL served via GET /telemetry-config (default http://localhost:4318)
#   SENTRY_DSN                   Sentry SaaS DSN served via GET /telemetry-config; empty = frontend error reporting off (default)
#   SENTRY_AUTH_TOKEN             Sentry API token for scripted receipt checks only; empty = none (default)
#   GF_SECURITY_ADMIN_PASSWORD   Grafana admin password for the obs compose profile (see .env.example)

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
RUN CGO_ENABLED=0 go build -tags embedweb -o /gateway ./cmd/gateway
FROM alpine:3.24
COPY --from=build /gateway /gateway
EXPOSE 8080
CMD ["/gateway"]

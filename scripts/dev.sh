#!/bin/sh
# One-command local dev: Go gateway (:8080, live seed data) + vite dev
# server (HMR, /v1 proxied to the gateway per web/vite.config.ts).
# Usage: ./scripts/dev.sh (or `make dev` from the repo root).
# Ctrl-C stops both. Dev-safe env only; production behavior untouched.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

GATEWAY_PID=""
VITE_PID=""
cleanup() {
	# shellcheck disable=SC2086
	[ -n "$GATEWAY_PID" ] && kill "$GATEWAY_PID" 2>/dev/null || true
	[ -n "$VITE_PID" ] && kill "$VITE_PID" 2>/dev/null || true
}
trap cleanup INT TERM EXIT

	# Seed users come from SEED_ADMIN_PASSWORD / SEED_BUYER_PASSWORD when set
	# (see .env.example); otherwise the gateway falls back to dev-only seed
	# passwords because ALLOW_INSECURE_DEV=1 is set below.
	ALLOW_INSECURE_DEV=1 PORT=8080 \
		SEED_ADMIN_PASSWORD="${SEED_ADMIN_PASSWORD:-}" \
		SEED_BUYER_PASSWORD="${SEED_BUYER_PASSWORD:-}" \
		go run ./cmd/gateway &
GATEWAY_PID=$!

# Let vite start against a live backend, not a refused connection.
i=0
while [ "$i" -lt 50 ]; do
	if curl -sf "http://localhost:8080/v1/catalog?page_size=1" >/dev/null 2>&1; then
		break
	fi
	i=$((i + 1))
	sleep 0.2
done

if ! kill -0 "$GATEWAY_PID" 2>/dev/null; then
	echo "dev: gateway failed to start (is :8080 already in use? stop the compose gateway first)" >&2
	exit 1
fi

pnpm --dir "$ROOT/web" run dev &
VITE_PID=$!

wait

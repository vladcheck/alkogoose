#!/bin/sh
# One-command redeploy: rebuild the compose stack and smoke-verify it.
# Usage: ./scripts/redeploy.sh (or `make redeploy` from the repo root).
# Leaves the stack RUNNING. Refuses on a dirty tree unless ALLOW_DIRTY=1.
set -eu

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

GATEWAY_URL="${GATEWAY_URL:-http://localhost:8080}"
STORYBOOK_URL="${STORYBOOK_URL:-http://localhost:6006}"
SWAGGER_URL="${SWAGGER_URL:-http://localhost:8081}"
SEED_BUYER_EMAIL="${SEED_BUYER_EMAIL:-ivan.petrov@example.com}"
# The smoke login needs the dev seed buyer's password, and the compose gateway
# seeds that same buyer from it — both MUST come from the environment (export
# SEED_ADMIN_PASSWORD / SEED_BUYER_PASSWORD or set them in .env, sourced below).
# Never embed a literal password here; committed secrets trip secret scanners.
SEED_BUYER_PASSWORD="${SEED_BUYER_PASSWORD:-}"
SEED_ADMIN_PASSWORD="${SEED_ADMIN_PASSWORD:-}"

fail() {
	echo "redeploy: ERROR: $*" >&2
	exit 1
}

# 1. Refuse to deploy uncommitted work (it hides what is actually live).
if [ -n "$(git status --short)" ]; then
	if [ "${ALLOW_DIRTY:-0}" = "1" ]; then
		echo "redeploy: WARNING: proceeding with uncommitted changes (ALLOW_DIRTY=1)."
		echo "redeploy: WARNING: acceptable for local-only throwaway runs ONLY — never for shared state."
	else
		echo "redeploy: ERROR: working tree is dirty — commit first, then redeploy:" >&2
		git status --short >&2
		echo "redeploy: (bypass with ALLOW_DIRTY=1 for local-only throwaway runs; never for shared state)" >&2
		exit 1
	fi
fi

# 2. Bring the db up first and wait until healthy — a fresh volume has no
# schema yet, and the probe below needs a live db to answer.
docker compose up -d db
echo "redeploy: waiting for db healthy..."
DB_HEALTH="unknown"
i=0
while [ "$i" -lt 30 ]; do
	DB_CID="$(docker compose ps -q db 2>/dev/null || true)"
	if [ -n "$DB_CID" ]; then
		DB_HEALTH="$(docker inspect --format='{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$DB_CID" 2>/dev/null || true)"
		[ -n "$DB_HEALTH" ] || DB_HEALTH="unknown"
	fi
	[ "$DB_HEALTH" = "healthy" ] && break
	i=$((i + 1))
	sleep 5
done
[ "$DB_HEALTH" = "healthy" ] || fail "db not healthy within ~150s (db: $DB_HEALTH); inspect with 'docker compose ps' and 'docker compose logs db'"

# 3. Migrate (idempotent, goose-tracked): safe to run on every deploy —
# pending migrations apply in order, a migrated DB is a clean no-op.
# Fail hard if migration fails — an unmigrated db seeds nothing and serves
# an empty catalog with a clean log.
echo "redeploy: applying migrations (db/migrations via make migrate-up)..."
if [ -f "$ROOT/.env" ]; then
	set -a
	# shellcheck disable=SC1091
	. "$ROOT/.env"
	set +a
fi
# pgx/libpq PG* convention (no password inside a URL here): cmd/migrate
# falls back to these when DATABASE_URL is unset.
PGHOST="${PGHOST:-localhost}" PGPORT="${PGPORT:-5433}" \
PGUSER="${POSTGRES_USER:-alkogoose}" PGPASSWORD="${POSTGRES_PASSWORD:?set POSTGRES_PASSWORD in .env}" \
PGDATABASE="${POSTGRES_DB:-alkogoose}" PGSSLMODE="${PGSSLMODE:-disable}" \
	make migrate-up || fail "migrations failed"
echo "redeploy: migrations applied (or already current)"

# 4. Rebuild + start.
docker compose --profile frontend up -d --build

# 5. Wait for db healthy + gateway up + catalog reachable (bounded ~5 min, 5s steps).
echo "redeploy: waiting for db healthy + gateway up + catalog reachable..."
DB_HEALTH="unknown"
GW_STATE="unknown"
READY=""
i=0
while [ "$i" -lt 60 ]; do
	DB_CID="$(docker compose ps -q db 2>/dev/null || true)"
	GW_CID="$(docker compose ps -q gateway 2>/dev/null || true)"
	if [ -n "$DB_CID" ]; then
		DB_HEALTH="$(docker inspect --format='{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$DB_CID" 2>/dev/null || true)"
		[ -n "$DB_HEALTH" ] || DB_HEALTH="unknown"
	fi
	if [ -n "$GW_CID" ]; then
		GW_STATE="$(docker inspect --format='{{.State.Status}}' "$GW_CID" 2>/dev/null || true)"
		[ -n "$GW_STATE" ] || GW_STATE="unknown"
	fi
	if [ "$DB_HEALTH" = "healthy" ] && [ "$GW_STATE" = "running" ] \
		&& curl -sf "$GATEWAY_URL/v1/catalog?page_size=1" >/dev/null 2>&1; then
		READY=1
		break
	fi
	i=$((i + 1))
	sleep 5
done
[ -n "$READY" ] || fail "stack not ready within ~5 min (db: $DB_HEALTH, gateway: $GW_STATE); inspect with 'docker compose --profile frontend ps' and 'docker compose logs'"

# 6. Smoke-verify. Each check is a hard failure.

CATALOG_JSON="$(curl -sf "$GATEWAY_URL/v1/catalog?page_size=1")" \
	|| fail "GET /v1/catalog failed (gateway not serving the catalog)"
TOTAL="$(printf '%s' "$CATALOG_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin)["page"]["total"])')" \
	|| fail "could not parse catalog total (need python3 + page.total in response)"
[ "$TOTAL" = "203" ] || fail "catalog total mismatch: got '$TOTAL', want 203"

CODE="$(curl -s -o /dev/null -w '%{http_code}' "$STORYBOOK_URL")" \
	|| fail "storybook :6006 unreachable"
[ "$CODE" = "200" ] || fail "storybook :6006 returned HTTP $CODE, want 200"

CODE="$(curl -s -o /dev/null -w '%{http_code}' "$SWAGGER_URL")" \
	|| fail "swagger-ui :8081 unreachable"
[ "$CODE" = "200" ] || fail "swagger-ui :8081 returned HTTP $CODE, want 200"

if [ -z "$SEED_ADMIN_PASSWORD" ]; then
	fail "SEED_ADMIN_PASSWORD is not set (export it or set it in .env; the compose gateway seeds the admin roster from it — see .env.example)"
fi
if [ -z "$SEED_BUYER_PASSWORD" ]; then
	fail "SEED_BUYER_PASSWORD is not set (export it before running; the dev seed buyer password lives outside this repo, e.g. in your local password manager — see .env.example)"
fi
LOGIN_JSON="$(curl -sf -X POST "$GATEWAY_URL/v1/auth/login" \
	-H 'Content-Type: application/json' \
	-d "{\"email\":\"$SEED_BUYER_EMAIL\",\"password\":\"$SEED_BUYER_PASSWORD\"}")" \
	|| fail "seed buyer login failed ($SEED_BUYER_EMAIL)"
TOKEN="$(printf '%s' "$LOGIN_JSON" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("access_token") or "")')" \
	|| fail "could not parse login response (need python3 + access_token)"
[ -n "$TOKEN" ] || fail "login response has no access_token for $SEED_BUYER_EMAIL"

ME_JSON="$(curl -sf "$GATEWAY_URL/v1/me" -H "Authorization: Bearer $TOKEN")" \
	|| fail "GET /v1/me failed for $SEED_BUYER_EMAIL"
printf '%s' "$ME_JSON" | python3 -c '
import json, sys
me = json.load(sys.stdin)
addrs = me.get("addresses") or []
ok = any(a.get("is_default") is True and "moscow" in str(a.get("city", "")).lower() for a in addrs)
sys.exit(0 if ok else 1)' \
	|| fail "GET /v1/me has no Moscow is_default:true address for $SEED_BUYER_EMAIL"

echo "Gateway:   $GATEWAY_URL (catalog total=203, buyer login + Moscow default address OK)"
echo "Storybook: $STORYBOOK_URL (HTTP 200)"
echo "Swagger:   $SWAGGER_URL (HTTP 200)"
echo "Database:  localhost:5433 (container healthy)"
echo "redeploy: done — stack left RUNNING"

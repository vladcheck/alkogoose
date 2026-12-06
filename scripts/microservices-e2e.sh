#!/usr/bin/env bash
# Microservices e2e (ADR-0005): split stack behind the thin gateway.
# Flow 1 purchase, Flow 2 vibe, Flow 3 admin + Kafka proof (audit rows,
# catalog→vibe reindex). Prints PASS:/FAIL: per check, exit 0 only if all pass.
set -u
cd "$(dirname "$0")/.." || exit 2

BASE="${BASE:-http://localhost:8080}"
PASS=0; FAIL=0
pass() { echo "PASS: $1"; PASS=$((PASS + 1)); }
fail() { echo "FAIL: $1"; FAIL=$((FAIL + 1)); }
for cmd in curl python3; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "FAIL: missing $cmd"; exit 1; }
done
[ -f .env ] && { set -a; . ./.env; set +a; }

CURL="curl -s --max-time 10"
jget() { python3 -c "import sys,json;print(json.load(sys.stdin)$1)"; }
code() { $CURL -o /dev/null -w '%{http_code}' "$@"; }

# --- plumbing: gateway + four services answer directly (separate processes)
[ "$(code "$BASE/telemetry-config")" = "200" ] && pass "gateway healthy" || { fail "gateway healthy"; exit 1; }
# Direct-service ports follow BASE when it carries an explicit port:
# BASE=http://host:28080 → services on 28081-28084 (override files).
BASE_PORT="${BASE##*:}"
case "$BASE_PORT" in
  ''|*[!0-9]*) SVC_PORTS="8081 8082 8083 8084" ;;
  *) SVC_PORTS="$((BASE_PORT + 1)) $((BASE_PORT + 2)) $((BASE_PORT + 3)) $((BASE_PORT + 4))" ;;
esac
SVC_HOST="$(echo "$BASE" | python3 -c "import sys,urllib.parse as u;print(u.urlsplit(sys.stdin.read().strip()).hostname or 'localhost')")"
i=0
for port in $SVC_PORTS; do
  if [ "$(code "http://$SVC_HOST:$port/telemetry-config")" = "200" ]; then i=$((i + 1)); fi
done
[ "$i" = "4" ] && pass "4 services answer directly" || fail "4 services answer directly ($i/4)"

# --- flow 1: purchase (guest catalog → register → cart → order → pay)
[ -n "$($CURL "$BASE/v1/catalog?page_size=1" | jget "['items'][0]['id']" 2>/dev/null)" ] \
  && pass "flow1: guest catalog" || fail "flow1: guest catalog"
MAIL="e2e-split-$RANDOM$RANDOM@example.com"
REG=$($CURL -X POST "$BASE/v1/auth/register" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$MAIL\",\"password\":\"secret123\",\"full_name\":\"E2E\",\"birthdate\":\"2000-01-01\"}")
TOK=$(echo "$REG" | jget "['access_token']" 2>/dev/null)
[ -n "$TOK" ] && pass "flow1: register" || { fail "flow1: register"; echo "$REG"; exit 1; }
A() { $CURL -H "Authorization: Bearer $TOK" "$@"; }
[ "$(A "$BASE/v1/me" -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "flow1: me (identity)" || fail "flow1: me (identity)"
SHOP=$(A "$BASE/v1/shops" | jget "['shops'][0]['id']")
PROD=$(A "$BASE/v1/catalog?shop_id=$SHOP&page_size=50" | python3 -c "import sys,json;print([i['id'] for i in json.load(sys.stdin)['items'] if i.get('in_stock')][0])" 2>/dev/null)
[ -n "$PROD" ] || { fail "flow1: no in-stock product"; exit 1; }
A -X PUT "$BASE/v1/cart/shop" -H 'Content-Type: application/json' -d "{\"shop_id\":\"$SHOP\"}" >/dev/null
A -X PUT "$BASE/v1/cart" -H 'Content-Type: application/json' \
  -d "{\"items\":[{\"product_id\":\"$PROD\",\"qty\":1}]}" >/dev/null
[ "$(A -X POST "$BASE/v1/cart/sync" -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "flow1: cart (orders)" || fail "flow1: cart (orders)"
SLOT="$((RANDOM % 10 + 8)):$((RANDOM % 60))"
ORESP=$(A -X POST "$BASE/v1/orders" -H 'Content-Type: application/json' -d "{\"slot\":\"$SLOT\"}")
if echo "$ORESP" | grep -q slot_busy; then
  SLOT=$(echo "$ORESP" | jget "['suggested_slot']" 2>/dev/null)
  ORESP=$(A -X POST "$BASE/v1/orders" -H 'Content-Type: application/json' -d "{\"slot\":\"$SLOT\"}")
fi
OID=$(echo "$ORESP" | jget "['id']" 2>/dev/null)
[ -n "$OID" ] && pass "flow1: order created" || fail "flow1: order created"
[ "$(A -X POST "$BASE/v1/orders/$OID/pay" -H 'Content-Type: application/json' -d '{"provider":"stub"}' -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "flow1: order paid" || fail "flow1: order paid"

# --- flow 2: vibe (single text window → cards with reasons)
VIBE=$($CURL -X POST "$BASE/v1/vibe/recommendations" -H 'Content-Type: application/json' \
  -d '{"vibe_text":"тихое сухое вино на вечер","limit":3}')
[ -n "$(echo "$VIBE" | jget "['items'][0]['card']['id']" 2>/dev/null)" ] \
  && pass "flow2: recommendations" || { fail "flow2: recommendations"; echo "$VIBE" | head -c 300; echo; }
[ -n "$(echo "$VIBE" | jget "['items'][0]['reason']" 2>/dev/null)" ] \
  && pass "flow2: reasons" || fail "flow2: reasons"
[ "$(code "$BASE/v1/vibe/occasions")" = "200" ] \
  && pass "flow2: occasions" || fail "flow2: occasions"

# --- flow 3: admin (users, products, orders)
[ -n "${SEED_ADMIN_PASSWORD:-}" ] || { fail "flow3: SEED_ADMIN_PASSWORD unset"; echo "PASS=$PASS FAIL=$FAIL"; exit 1; }
ALOGIN=$($CURL -X POST "$BASE/v1/auth/login" -H 'Content-Type: application/json' \
  -d "{\"email\":\"admin@alkogoose.local\",\"password\":\"$SEED_ADMIN_PASSWORD\"}")
ATOK=$(echo "$ALOGIN" | jget "['access_token']" 2>/dev/null)
[ -n "$ATOK" ] && pass "flow3: admin login" || { fail "flow3: admin login"; exit 1; }
AA() { $CURL -H "Authorization: Bearer $ATOK" "$@"; }
[ "$(AA "$BASE/v1/admin/users" -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "flow3: admin users (identity)" || fail "flow3: admin users (identity)"
UNIQ="e2esplit$RANDOM"
NP=$(AA -X POST "$BASE/v1/admin/products" -H 'Content-Type: application/json' -d "{
  \"sku\":\"E2E-$UNIQ\",\"name\":\"E2E Split $UNIQ\",\"description\":\"unicorn $UNIQ astral dry\",
  \"kind\":\"wine\",\"brand\":\"E2E\",\"abv_bp\":1200,\"abv_mode\":\"exact\",
  \"volume_ml\":750,\"price\":{\"amount_minor\":99000,\"currency\":\"RUB\"},
  \"tags\":[\"dry\",\"$UNIQ\"]}")
NPID=$(echo "$NP" | jget "['id']" 2>/dev/null)
[ -n "$NPID" ] && pass "flow3: admin product create" || { fail "flow3: admin product create"; echo "$NP" | head -c 300; echo; }
[ "$(AA -X PATCH "$BASE/v1/admin/products/$NPID" -H 'Content-Type: application/json' -d '{"name":"E2E Split patched"}' -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "flow3: admin product patch" || fail "flow3: admin product patch"
[ "$(AA "$BASE/v1/admin/orders" -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "flow3: admin orders (orders)" || fail "flow3: admin orders (orders)"
[ "$(AA -X PATCH "$BASE/v1/admin/orders/$OID/status" -H 'Content-Type: application/json' -d '{"status":"delivering"}' -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "flow3: admin order status" || fail "flow3: admin order status"

# --- Kafka proof 1: orders → audit landed in event_audit
if command -v docker >/dev/null 2>&1; then
  AUDIT=0
  # Relay backoff grows to 30s when idle: poll up to a minute.
  for _ in $(seq 1 20); do
    AUDIT=$(docker compose exec -T db psql -U "${POSTGRES_USER:-alkogoose}" -d "${POSTGRES_DB:-alkogoose}" \
      -tAc "select count(*) from event_audit where order_id = '$OID'" 2>/dev/null | tr -d ' \n')
    [ "${AUDIT:-0}" -ge 1 ] 2>/dev/null && break
    sleep 3
  done
  [ "${AUDIT:-0}" -ge 1 ] 2>/dev/null \
    && pass "kafka: order events audited ($AUDIT)" || fail "kafka: order events audited (got '${AUDIT:-?}')"
else
  echo "SKIP: kafka audit check (no docker)"
fi
# --- Kafka proof 2: catalog → vibe reindexed the new product
# (product_embeddings row appears; matching it via scoring would be flaky —
# nonce words rank by vectors, not dict hits).
if [ -z "$NPID" ]; then
  fail "kafka: vibe reindexed new product (no product id)"
elif ! command -v docker >/dev/null 2>&1; then
  echo "SKIP: kafka reindex check (no docker)"
else
  EMBED=0
  for _ in $(seq 1 20); do
    EMBED=$(docker compose exec -T db psql -U "${POSTGRES_USER:-alkogoose}" -d "${POSTGRES_DB:-alkogoose}" \
      -tAc "select count(*) from product_embeddings where product_id = '$NPID'" 2>/dev/null | tr -d ' \n')
    [ "${EMBED:-0}" -ge 1 ] 2>/dev/null && break
    sleep 3
  done
  [ "${EMBED:-0}" -ge 1 ] 2>/dev/null \
    && pass "kafka: vibe reindexed new product" || fail "kafka: vibe reindexed new product (got '${EMBED:-?}')"
fi

echo "PASS=$PASS FAIL=$FAIL"
[ "$FAIL" = "0" ]

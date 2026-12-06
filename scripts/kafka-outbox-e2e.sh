#!/usr/bin/env bash
# Kafka outbox e2e (Task 5): isolated compose project (db+kafka+gateway),
# buyer flow covering all 5 publish points, console-consumer + event_audit
# checks, consumer restart, broker-down survival. The gateway runs embedded
# (IDENTITY_URL empty): relay+consumer logic is shared with the split
# services, topology is covered by microservices-e2e.sh.
# Prints PASS:/FAIL: per check, exit 0 only if all pass.
set -u
cd "$(dirname "$0")/.." || exit 2

BASE="${BASE:-http://localhost:29080}"
PASS=0; FAIL=0
pass() { echo "PASS: $1"; PASS=$((PASS + 1)); }
fail() { echo "FAIL: $1"; FAIL=$((FAIL + 1)); }
for cmd in docker curl python3; do
  command -v "$cmd" >/dev/null 2>&1 || { echo "FAIL: missing $cmd"; exit 1; }
done
[ -f .env ] && { set -a; . ./.env; set +a; }
: "${POSTGRES_USER:=alkogoose}"
: "${POSTGRES_DB:=alkogoose}"
export WEBHOOK_SECRET="${WEBHOOK_SECRET:-$(python3 -c 'import secrets; print(secrets.token_hex(16))')}"
# Own compose project: never touches the dev stack's containers, volumes or
# consumer offsets. Host :8080/:18080 are taken by unrelated stands, so the
# e2e gateway publishes on :29080 via a temp override file (kept out of the
# repo). The override also carries DATABASE_URL (the compose file's explicit
# mapping wins over an exported variable), WEBHOOK_SECRET (orders-only in
# split mode), IDENTITY_URL="" (force embedded gateway) and a per-run
# consumer group (fresh offsets every run).
# Assumes dev-only secrets have no double-quote/backslash.
TS=$(date +%s)
export COMPOSE_PROJECT_NAME="e2e-outbox-stand"
OVR=/tmp/kafka-outbox-e2e.override.yml
{
echo 'services:'
echo '  db:'
echo '    ports: !override'
echo '      - "55433:5432"'
echo '  kafka:'
echo '    ports: !override'
echo '      - "19094:9094"'
echo '  gateway:'
echo '    ports: !override'
echo '      - "29080:8080"'
echo '    environment:'
echo "      DATABASE_URL: \"postgres://$POSTGRES_USER:$POSTGRES_PASSWORD@db:5432/${E2E_DB:-alkogoose_e2e}?sslmode=disable\""
echo "      WEBHOOK_SECRET: \"$WEBHOOK_SECRET\""
echo '      IDENTITY_URL: ""'
echo "      KAFKA_GROUP_ID: \"e2e-audit-$TS\""
echo '      KAFKA_BROKERS: "kafka:9092"'
} > "$OVR"
export COMPOSE_FILE="$PWD/docker-compose.yml:$OVR"
export COMPOSE_PROFILES=frontend
export BASE="http://localhost:29080"

PSQLA="docker compose exec -T -e PGPASSFILE=/tmp/e2e-pgpass db psql -h localhost -U $POSTGRES_USER -d postgres -tAX -c"
PSQL="docker compose exec -T -e PGPASSFILE=/tmp/e2e-pgpass db psql -h localhost -U $POSTGRES_USER -d ${E2E_DB:-alkogoose_e2e} -tAX -c"
CURL="curl -s --max-time 10"

echo "== up =="
# Non-destructive stand: the shared dev database is known-drifted (goose
# version ahead of the real schema), so e2e runs in a throwaway database
# that the gateway migrates cleanly on boot.
docker compose up -d db kafka >/dev/null 2>&1 || { echo "FAIL: compose up"; exit 1; }
# psql auth without password literals (GitGuardian-friendly): a pgpass file
# copied into the db container; libpq picks it up via PGPASSFILE.
[ -n "$(printenv POSTGRES_PASSWORD)" ] || { echo "set POSTGRES_PASSWORD"; exit 1; }
PGPASS=$(mktemp)
trap 'rm -f "$PGPASS"' EXIT
printf 'localhost:5432:*:%s:%s\n' "$POSTGRES_USER" "$POSTGRES_PASSWORD" > "$PGPASS"
chmod 600 "$PGPASS"
docker cp "$PGPASS" "$(docker compose ps -q db):/tmp/e2e-pgpass" >/dev/null || { echo "FAIL: pgpass copy"; exit 1; }
# The gateway image may predate the worktree (embedded migrations + relay):
# rebuild it so the e2e stand always tests current code.
docker compose build gateway > /tmp/e2e-build.log 2>&1 || { tail -5 /tmp/e2e-build.log; echo "FAIL: build gateway"; exit 1; }
$PSQLA "DROP DATABASE IF EXISTS ${E2E_DB:-alkogoose_e2e} WITH (FORCE);" >/dev/null
$PSQLA "CREATE DATABASE ${E2E_DB:-alkogoose_e2e};" >/dev/null || { echo "FAIL: create e2e db"; exit 1; }
# Always recreate: the image may be rebuilt above and the database is fresh,
# so a reused container would serve stale code or a dropped database.
if ! docker compose up -d --no-deps --force-recreate gateway > /tmp/e2e-up.log 2>&1; then tail -5 /tmp/e2e-up.log; echo "FAIL: compose up gateway"; exit 1; fi
for _ in $(seq 1 45); do
  [ "$($CURL -o /dev/null -w '%{http_code}' "$BASE/v1/catalog")" = "200" ] && break
  sleep 2
done
[ "$($CURL -o /dev/null -w '%{http_code}' "$BASE/v1/catalog")" = "200" ] && pass "gateway healthy" || { fail "gateway healthy"; exit 1; }
# The reader starts from FirstOffset, so backlog is read regardless; the
# short wait stays as harmless redundancy while the consumer group joins.
sleep 8

jget() { python3 -c "import sys,json; print(json.load(sys.stdin)$1)"; }

EMAIL="e2e-$TS@x.t"
E2E_PW=$(python3 -c "import secrets; print(secrets.token_hex(16))")
REG=$($CURL -X POST "$BASE/v1/auth/register" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$E2E_PW\",\"full_name\":\"E2E\",\"birthdate\":\"2000-01-01\"}")
TOK=$(echo "$REG" | jget "['access_token']" 2>/dev/null)
[ -n "$TOK" ] && pass "register" || { fail "register: $REG"; exit 1; }
A() { $CURL -H "Authorization: Bearer $TOK" "$@"; }

SHOP=$(A "$BASE/v1/shops" | jget "['shops'][0]['id']")
[ -n "$SHOP" ] && pass "shop picked ($SHOP)" || { fail "shops"; exit 1; }
A -X PUT "$BASE/v1/cart/shop" -H 'Content-Type: application/json' -d "{\"shop_id\":\"$SHOP\"}" >/dev/null
PROD=$(A "$BASE/v1/catalog?page_size=1" | jget "['items'][0]['id']")
[ -n "$PROD" ] && pass "catalog product ($PROD)" || { fail "catalog"; exit 1; }

new_order() { # qty slot -> prints order json
  A -X PUT "$BASE/v1/cart" -H 'Content-Type: application/json' \
    -d "{\"items\":[{\"product_id\":\"$PROD\",\"qty\":$1}]}" >/dev/null
  A -X POST "$BASE/v1/orders" -H 'Content-Type: application/json' -d "{\"slot\":\"$2\"}"
}
oid_of() { echo "$1" | jget "['id']" 2>/dev/null; }

# 1. create + pay
O1=$(oid_of "$(new_order 1 "e2e-s1")")
[ -n "$O1" ] && pass "create O1 ($O1)" || { fail "create O1"; exit 1; }
[ "$(A -X POST "$BASE/v1/orders/$O1/pay" -H 'Content-Type: application/json' -d '{"provider":"stub"}' -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "pay O1" || fail "pay O1"
# 2. create + cancel
O2=$(oid_of "$(new_order 1 "e2e-s2")")
[ "$(A -X POST "$BASE/v1/orders/$O2/cancel" -o /dev/null -w '%{http_code}')" = "200" ] \
  && pass "cancel O2" || fail "cancel O2"
# 3. unpayable -> recreate (stock zeroed via SQL, then restocked)
O3=$(oid_of "$(new_order 1 "e2e-s3")")
O3SHOP=$(A "$BASE/v1/orders/$O3" | jget "['shop_id']" 2>/dev/null)
$PSQL "UPDATE product_stock SET qty=0 WHERE product_id='$PROD'::uuid AND shop_id='$O3SHOP'::uuid" >/dev/null
[ "$(A -X POST "$BASE/v1/orders/$O3/pay" -H 'Content-Type: application/json' -d '{"provider":"stub"}' -o /dev/null -w '%{http_code}')" = "409" ] \
  && pass "pay O3 refused (unpayable)" || fail "pay O3 refused"
$PSQL "UPDATE product_stock SET qty=5 WHERE product_id='$PROD'::uuid AND shop_id='$O3SHOP'::uuid" >/dev/null
O4RESP=$(A -X POST "$BASE/v1/orders/$O3/recreate")
O4=$(echo "$O4RESP" | jget "['id']" 2>/dev/null)
[ -n "$O4" ] && [ "$O4" != "$O3" ] && pass "recreate O3 -> $O4" || { fail "recreate O3: $O4RESP"; O4=""; }
# 4. webhook (pending payment staged via SQL)
O5=$(oid_of "$(new_order 1 "e2e-s5")")
[ -n "$O5" ] || { fail "create O5"; exit 1; }
pass "create O5 ($O5)"
O5TOTAL=$(A "$BASE/v1/orders/$O5" | jget "['total']['amount_minor']" 2>/dev/null)
[ -n "$O5TOTAL" ] || { fail "O5 total empty"; exit 1; }
NEWID=$(python3 -c "import uuid; print(uuid.uuid4())")
PAYID=$($PSQL "INSERT INTO payments(order_id,amount_minor,currency,provider,status,idempotency_key) VALUES ('$O5',$O5TOTAL,'RUB','stub','pending','$NEWID') RETURNING id::text" | head -1 | tr -d '[:space:]')
[ -n "$PAYID" ] || { fail "stage O5 payment"; exit 1; }
WBODY=$(python3 -c "import json; print(json.dumps({'provider':'stub','payload':{'payment_id':'$PAYID','status':'succeeded'}}, separators=(',',':')))")
SIG=$(python3 -c "import hmac,hashlib; print(hmac.new(b'$WEBHOOK_SECRET', b'$WBODY', hashlib.sha256).hexdigest())")
WHRESP=$(curl -s --max-time 10 -w '\n%{http_code}' -X POST "$BASE/v1/webhooks/payment" -H 'Content-Type: application/json' -H "X-Signature: $SIG" -d "$WBODY")
WHCODE=$(echo "$WHRESP" | tail -1)
[ "$WHCODE" = "200" ] && pass "webhook O5" || { fail "webhook O5: code=$WHCODE body=$(echo "$WHRESP" | head -1)"; }

echo "== kafka topic =="
KAFKA_CID=$(docker compose ps -q kafka)
EVENTS=$(docker exec "$KAFKA_CID" /opt/kafka/bin/kafka-console-consumer.sh \
  --bootstrap-server localhost:9092 --topic alkogoose.orders --from-beginning \
  --timeout-ms 20000 --property print.key=true --property key.separator='|' 2>/dev/null)
check_ev() { # order event [json-key json-value]
  echo "$EVENTS" | ORDER="$1" EVENT="$2" K="$3" V="$4" python3 -c "
import sys, json, os
ok = False
for line in sys.stdin:
    line = line.strip()
    if '|' not in line: continue
    key, raw = line.split('|', 1)
    try: p = json.loads(raw)
    except Exception: continue
    if p.get('order_id') == os.environ['ORDER'] and p.get('event') == os.environ['EVENT']:
        k, v = os.environ['K'], os.environ['V']
        d = p.get('data', {})
        if not k or (k in d and (v == '' or str(d[k]) == v)):
            ok = True
print('yes' if ok else 'no')
" | grep -q yes
}
check_ev "$O1" order.created total_minor "" && pass "topic O1 created" || fail "topic O1 created"
check_ev "$O1" order.paid "" "" && pass "topic O1 paid" || fail "topic O1 paid"
check_ev "$O2" order.cancelled "" "" && pass "topic O2 cancelled" || fail "topic O2 cancelled"
check_ev "$O4" order.created prev_order_id "$O3" && pass "topic O4 recreated" || fail "topic O4 recreated"
check_ev "$O5" order.paid provider stub && pass "topic O5 webhook paid" || fail "topic O5 webhook paid"

echo "== audit =="
AUDIT=$($PSQL "SELECT event, order_id::text FROM event_audit WHERE order_id IN ('$O1','$O2','$O3','$O4','$O5') ORDER BY id")
AUDIT_N=$(echo "$AUDIT" | grep -c . || true)
[ "$AUDIT_N" = "8" ] && pass "audit 8 rows" || fail "audit rows=$AUDIT_N, want 8"
echo "$AUDIT" | grep -q "order.paid|$O5" && pass "audit O5 paid" || fail "audit O5 paid"

echo "== consumer restart =="
docker compose restart gateway >/dev/null 2>&1
for _ in $(seq 1 45); do
  [ "$($CURL -o /dev/null -w '%{http_code}' "$BASE/v1/catalog")" = "200" ] && break
  sleep 2
done
AUDIT_N2=$($PSQL "SELECT count(*) FROM event_audit WHERE order_id IN ('$O1','$O2','$O3','$O4','$O5')" | tr -d ' ')
[ "$AUDIT_N2" = "8" ] && pass "audit stable after restart" || fail "audit after restart=$AUDIT_N2"

echo "== broker down =="
# SIGSTOP freeze (not stop/start): a KRaft single node does not reliably
# resume after stop/start, while pause stalls TCP I/O like a partition.
docker compose pause kafka >/dev/null 2>&1
O6=$(oid_of "$(new_order 1 "e2e-s6")")
[ -n "$O6" ] && pass "create during outage ($O6)" || fail "create during outage"
UNPUB=$($PSQL "SELECT count(*) FROM event_outbox WHERE published_at IS NULL" | tr -d ' ')
[ "$UNPUB" -ge 1 ] && pass "outbox holds $UNPUB unpublished" || fail "outbox drain during outage"
docker compose unpause kafka >/dev/null 2>&1
FOUND=no
for _ in $(seq 1 60); do
  if $PSQL "SELECT 1 FROM event_audit WHERE order_id='$O6'::uuid AND event='order.created'" | grep -q 1; then FOUND=yes; break; fi
  sleep 2
done
[ "$FOUND" = "yes" ] && pass "audit caught up after restart" || fail "audit catch-up"

echo "== $PASS passed, $FAIL failed =="
[ "$FAIL" = "0" ]

#!/bin/sh
# Shared helpers for chaos-*.sh (sourced). Needs curl, openssl, awk, docker compose.
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
COMPOSE_DIR="$ROOT/deploy/microservices"
BASE_URL="${BASE_URL:-http://localhost:8088}"
RUN_ID="$(date +%s)-$$"
TMP="$(mktemp -d)"
OUT="$TMP/summary.md"; : > "$OUT"

dc() { docker compose -f "$COMPOSE_DIR/docker-compose.yml" "$@"; }
say() { printf '%s\n' "$*" | tee -a "$OUT"; }

if [ -z "${JWT_SECRET:-}" ] && [ -f "$COMPOSE_DIR/.env" ]; then
  JWT_SECRET="$(sed -n 's/^JWT_SECRET=//p' "$COMPOSE_DIR/.env" | head -1)"
fi
: "${JWT_SECRET:?set JWT_SECRET (or fill deploy/microservices/.env)}"
TOKEN="$(JWT_SECRET="$JWT_SECRET" "$ROOT/scripts/mint-jwt.sh")"  # valid 1h

# First JSON string value for a key (no jq). Wrong only if a nested object repeats the key before data.
jget() { grep -o "\"$1\":\"[^\"]*\"" | head -1 | cut -d'"' -f4; }

# post_order <idempotency-key> -> prints "<http_code> <seconds> <order-id>"
post_order() {
  code="$(curl -s -o "$TMP/body" -w '%{http_code} %{time_total}' --max-time 10 \
    -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
    -d "{\"customerId\":\"chaos\",\"idempotencyKey\":\"$1\",\"items\":[{\"productId\":\"mp-001\",\"quantity\":1}]}" \
    "$BASE_URL/orders" || true)"
  echo "${code:-000 0} $(jget id < "$TMP/body")"
}

# order_status <id> -> status string, empty on error
order_status() {
  curl -s --max-time 5 -H "Authorization: Bearer $TOKEN" "$BASE_URL/orders/$1" | jget status
}

# wait_final <ids-file> <timeout-s> -> writes "<id> <status>" to $TMP/final; returns 0 if all final.
# Polls every 2s; a 429 from Kong's rate limit shows as empty status and is retried (raise RATE_LIMIT_PER_MIN for big runs).
wait_final() {
  end=$(( $(date +%s) + $2 ))
  while :; do
    : > "$TMP/final"; open=0
    while read -r id; do
      s="$(order_status "$id")"
      case "$s" in confirmed|failed) ;; *) open=$((open+1)); s="${s:-pending}";; esac
      echo "$id $s" >> "$TMP/final"
    done < "$1"
    [ "$open" -eq 0 ] && return 0
    [ "$(date +%s)" -ge "$end" ] && return 1
    sleep 2
  done
}

# p95 / max of a column of seconds (stdin) in ms
lat_stats() { sort -n | awk '{a[NR]=$1} END{if(!NR){print "p95=n/a max=n/a";exit} i=int(NR*0.95); if(i<1)i=1; printf "p95=%.0fms max=%.0fms", a[i]*1000, a[NR]*1000}'; }

queue_depth() { dc exec -T rabbitmq rabbitmqctl list_queues name messages --quiet 2>/dev/null | grep -i inventory || echo "(no inventory queue found)"; }

# save_summary <name> : copy summary to docs/chaos only when --save was passed
save_summary() {
  [ "${SAVE:-0}" = 1 ] || return 0
  f="$ROOT/docs/chaos/$1-$(date +%F).md"
  mkdir -p "$ROOT/docs/chaos"; cp "$OUT" "$f"; echo "saved $f"
}

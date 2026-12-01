#!/bin/sh
# Chaos: stop catalog; orders must fail fast (breaker), cached products keep serving; then recover.
# Usage: scripts/chaos-catalog.sh [--save]
set -u
SAVE=0; [ "${1:-}" = "--save" ] && SAVE=1
. "$(dirname "$0")/chaos-lib.sh"
trap 'dc start catalog >/dev/null 2>&1; rm -rf "$TMP"' EXIT

say "# Chaos: catalog down ($(date -u +%FT%TZ))"
# Warm the Redis cache for these ids before the outage.
for p in mp-001 mp-002 mp-003; do curl -s -o /dev/null "$BASE_URL/products/$p"; done
b=$(curl -s -o /dev/null -w '%{http_code}' "$BASE_URL/products/mp-001"); say "- before: GET /products/mp-001 = $b"

dc stop catalog >/dev/null || { say "FAIL: cannot stop catalog"; exit 1; }
sleep 1
say "## During outage"
say "- POST /orders, 15 sequential (status, seconds):"
i=0
while [ $i -lt 15 ]; do
  set -- $(post_order "chaos-cat-$RUN_ID-$i"); echo "    #$((i+1)): $1 $2" | tee -a "$OUT"; i=$((i+1))
done
# "<http_code> <seconds>": 000 with a long time = client timeout, not a Kong answer.
say "- cached ids (mp-001..003): $(for p in mp-001 mp-002 mp-003; do curl -s -o /dev/null -w '%{http_code} %{time_total}s; ' --max-time 30 "$BASE_URL/products/$p"; done)"
say "- uncached id (mp-019): $(curl -s -o /dev/null -w '%{http_code} %{time_total}s' --max-time 30 "$BASE_URL/products/mp-019")"

dc start catalog >/dev/null || { say "FAIL: cannot start catalog"; exit 1; }
t0=$(date +%s); rc=1
# Breaker may stay open for its cooldown, so retry rather than expect an instant 202.
while [ $(( $(date +%s) - t0 )) -lt 90 ]; do
  set -- $(post_order "chaos-cat-$RUN_ID-rec-$(date +%s)")
  [ "$1" = 202 ] && { rc=0; break; }; sleep 2
done
say "## Recovery"
if [ $rc -eq 0 ]; then say "- POST /orders accepted again after $(( $(date +%s) - t0 ))s (incl. container start)"; say "RESULT: recovered"
else say "- no 202 within 90s"; say "RESULT: FAIL"; fi
save_summary chaos-catalog
exit $rc

#!/bin/sh
# Chaos: stop inventory for 30s while orders keep arriving; prove no cascade and full drain on restart.
# Usage: scripts/chaos-inventory.sh [--save]   (stack up + seeded; raise RATE_LIMIT_PER_MIN first, see docs/chaos/README.md)
set -u
SAVE=0; [ "${1:-}" = "--save" ] && SAVE=1
. "$(dirname "$0")/chaos-lib.sh"
trap 'dc start inventory >/dev/null 2>&1; rm -rf "$TMP"' EXIT  # never leave inventory stopped

say "# Chaos: inventory down ($(date -u +%FT%TZ))"

# (a) baseline
: > "$TMP/base"
i=0; while [ $i -lt 20 ]; do
  set -- $(post_order "chaos-inv-$RUN_ID-base-$i"); [ "$1" = 202 ] && echo "$3" >> "$TMP/base"; i=$((i+1))
done
wait_final "$TMP/base" 60 || { say "FAIL: baseline orders not final in 60s"; cat "$TMP/final"; exit 1; }
base_ok=$(grep -c ' confirmed$' "$TMP/final"); say "- baseline: $base_ok/20 confirmed"
[ "$base_ok" -eq 20 ] || { say "FAIL: baseline not clean (out of stock? re-seed)"; exit 1; }

# (b) outage
dc stop inventory >/dev/null || { say "FAIL: cannot stop inventory"; exit 1; }
sleep 1

# (c) 30s of traffic
: > "$TMP/acc"; : > "$TMP/lat"; : > "$TMP/codes"; : > "$TMP/prod"
end=$(( $(date +%s) + 30 )); n=0; nextprod=0
while [ "$(date +%s)" -lt "$end" ]; do
  set -- $(post_order "chaos-inv-$RUN_ID-out-$n"); n=$((n+1))
  echo "$1" >> "$TMP/codes"; echo "$2" >> "$TMP/lat"
  [ "$1" = 202 ] && echo "$3" >> "$TMP/acc"
  now=$(date +%s)
  if [ "$now" -ge "$nextprod" ]; then
    curl -s -o /dev/null -w '%{http_code}\n' --max-time 5 "$BASE_URL/products" >> "$TMP/prod"; nextprod=$((now+1))
  fi
  sleep 0.2
done

# (d) outage report
acc=$(wc -l < "$TMP/acc"); non=$(grep -vc '^202$' "$TMP/codes")
pok=$(grep -c '^200$' "$TMP/prod"); ptot=$(wc -l < "$TMP/prod")
wait_final "$TMP/acc" 0 || true
pend=$(grep -c ' pending$' "$TMP/final")
say "## During outage (30s)"
say "- orders sent: $n, accepted (202): $acc, non-202: $non"
say "- accept latency: $(lat_stats < "$TMP/lat")"
say "- /products success: $pok/$ptot"
say "- accepted orders still pending: $pend/$acc"
say "- inventory queue at outage:"; queue_depth | sed 's/^/    /' | tee -a "$OUT"

# (e) recovery
t0=$(date +%s); dc start inventory >/dev/null || { say "FAIL: cannot start inventory"; exit 1; }
rc=0; wait_final "$TMP/acc" 60 || rc=1
drain=$(( $(date +%s) - t0 ))
say "## After restart"
say "- time to drain: ${drain}s (includes container start + poll granularity)"
say "- final status counts:"
cut -d' ' -f2 "$TMP/final" | sort | uniq -c | sed 's/^ */    /' | tee -a "$OUT"
say "- inventory queue after drain:"; queue_depth | sed 's/^/    /' | tee -a "$OUT"
[ "$rc" -eq 0 ] && say "RESULT: PASS" || say "RESULT: FAIL (accepted orders stuck non-final)"
save_summary chaos-inventory
exit $rc

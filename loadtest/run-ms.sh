#!/usr/bin/env sh
# Usage: loadtest/run-ms.sh <label> [BASE_URL] [PEAK_VUS]   e.g. loadtest/run-ms.sh phase2-ms
# Needs JWT_SECRET (env) to mint a 1h token; or pass TOKEN directly. POLL_RATIO env (default 0.1) is forwarded.
set -eu
label="${1:?usage: run-ms.sh <label> [BASE_URL] [PEAK_VUS]}"
base_url="${2:-http://localhost:8088}"
vus="${3:-50}"
dir="$(cd "$(dirname "$0")" && pwd)"
token="${TOKEN:-$("$dir/../scripts/mint-jwt.sh")}"
mkdir -p "$dir/results"

docker run --rm --network host -u "$(id -u):$(id -g)" \
  -e BASE_URL="$base_url" -e PEAK_VUS="$vus" -e TOKEN="$token" -e POLL_RATIO="${POLL_RATIO:-0.1}" \
  -v "$dir:/loadtest" grafana/k6:0.55.0 run \
  --summary-export "/loadtest/results/$label.json" /loadtest/k6/order-flow-ms.js

# duration = sum of stages in order-flow-ms.js (30s+1m+30s); k6 summary-export has no duration field.
python3 - "$dir/results/$label.json" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))["metrics"]
dur = 120.0
reqs = m["http_reqs"]["count"]
print(f"requests/min:          {reqs / dur * 60:.0f}")
print(f"p95 http_req (ms):     {m['http_req_duration']['p(95)']:.1f}")
for k in ("order_accept_ms", "order_confirmed_ms"):
    v = m.get(k, {}).get("p(95)")
    print(f"p95 {k}: {'n/a (no samples)' if v is None else f'{v:.1f}'}")
print(f"error rate:            {m['app_errors']['value'] * 100:.2f}%")
PY

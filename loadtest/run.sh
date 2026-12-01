#!/usr/bin/env sh
# Usage: loadtest/run.sh <label> [BASE_URL] [PEAK_VUS]   e.g. loadtest/run.sh phase1-monolith
set -eu
label="${1:?usage: run.sh <label> [BASE_URL] [PEAK_VUS]}"
base_url="${2:-http://localhost:8080}"
vus="${3:-50}"
dir="$(cd "$(dirname "$0")" && pwd)"
mkdir -p "$dir/results"

docker run --rm --network host -u "$(id -u):$(id -g)" \
  -e BASE_URL="$base_url" -e PEAK_VUS="$vus" \
  -v "$dir:/loadtest" grafana/k6:0.55.0 run \
  --summary-export "/loadtest/results/$label.json" /loadtest/k6/order-flow.js

# duration = sum of stages in order-flow.js (30s+1m+30s); k6 summary-export has no duration field.
python3 - "$dir/results/$label.json" <<'PY'
import json, sys
m = json.load(open(sys.argv[1]))["metrics"]
dur = 120.0
reqs = m["http_reqs"]["count"]
print(f"requests/min: {reqs / dur * 60:.0f}")
print(f"p95 (ms):     {m['http_req_duration']['p(95)']:.1f}")
print(f"error rate:   {m['app_errors']['value'] * 100:.2f}%")
PY

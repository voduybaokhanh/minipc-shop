#!/bin/sh
# Prints an HS256 JWT for Kong consumer "demo" (iss = jwt key "demo"), valid 1h.
# Usage: JWT_SECRET=... scripts/mint-jwt.sh
set -eu
: "${JWT_SECRET:?set JWT_SECRET}"
b64url() { openssl base64 -A | tr '+/' '-_' | tr -d '='; }
header="$(printf '{"alg":"HS256","typ":"JWT"}' | b64url)"
payload="$(printf '{"iss":"demo","exp":%s}' "$(( $(date +%s) + 3600 ))" | b64url)"
sig="$(printf '%s.%s' "$header" "$payload" | openssl dgst -sha256 -hmac "$JWT_SECRET" -binary | b64url)"
printf '%s.%s.%s\n' "$header" "$payload" "$sig"

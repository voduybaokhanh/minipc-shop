#!/bin/sh
# Renders kong.yml from kong.yml.tmpl. Kong declarative files cannot read env, so do it here.
# Reads deploy/microservices/.env if present; env vars already set win.
set -eu
dir="$(cd "$(dirname "$0")" && pwd)"
if [ -f "$dir/.env" ]; then
  set -a
  # shellcheck disable=SC1091
  . "$dir/.env"
  set +a
fi
: "${JWT_SECRET:?set JWT_SECRET (deploy/microservices/.env)}"
RATE_LIMIT_PER_MIN="${RATE_LIMIT_PER_MIN:-600}"
export JWT_SECRET RATE_LIMIT_PER_MIN
envsubst '${JWT_SECRET} ${RATE_LIMIT_PER_MIN}' < "$dir/kong.yml.tmpl" > "$dir/kong.yml"
echo "rendered $dir/kong.yml (rate limit ${RATE_LIMIT_PER_MIN}/min)"

#!/bin/sh
# Sets the shared dev password on the per-module roles created by init.sql.
set -eu
for m in catalog inventory payment notification order; do
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
    -c "ALTER ROLE ${m}_app PASSWORD '${PG_APP_PASSWORD}'"
done

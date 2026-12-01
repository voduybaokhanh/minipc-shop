#!/bin/sh
# Sets the shared dev password on the per-service roles created by init.sql.
set -eu
for svc in catalog inventory order payment notification; do
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
    -c "ALTER ROLE \"${svc}\" PASSWORD '${PG_APP_PASSWORD}'"
done

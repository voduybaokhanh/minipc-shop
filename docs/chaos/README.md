# Chaos experiments

Two scripts stop one service of the Phase 2 stack and observe the rest. They never run on their own and need the stack up and seeded (see repo README).

## Prerequisites

- `deploy/microservices/.env` filled (`JWT_SECRET` is read from it, or export it), `render-kong.sh` run.
- Raise `RATE_LIMIT_PER_MIN` (e.g. 1000000) and re-run `render-kong.sh`: the inventory run posts about 5 orders/s and polls each one, which exceeds the default 600/min.
- `BASE_URL` defaults to `http://localhost:8088`. Only `curl`, `openssl`, `awk` and `docker compose` are used.

```sh
scripts/chaos-inventory.sh          # prints a markdown summary
scripts/chaos-catalog.sh --save     # also writes docs/chaos/chaos-catalog-<date>.md
```

`--save` is the only way a file is written here: commit real measured output only, never edit numbers by hand. Both scripts restart the stopped service on exit, even on failure or Ctrl-C.

## chaos-inventory.sh: inventory dies, nothing cascades

Proves: order intake is decoupled from inventory by the broker and outbox.

Expected behavior:

- Baseline: 20 orders reach `confirmed`.
- While inventory is stopped, `POST /orders` keeps answering 202 at normal latency, `/products` keeps answering 200, and the accepted orders stay `pending`. Messages for inventory accumulate in its RabbitMQ queue.
- After `docker compose start inventory`, the queue drains and every accepted order reaches `confirmed` (or `failed` if stock ran out). The script exits non-zero if any accepted order stays non-final after 60 s.

A non-zero "non-202" count during the outage, or a growing latency, is a finding: record it.

## chaos-catalog.sh: catalog dies, order fails fast

Proves: the circuit breaker in order and the Redis cache in catalog contain a synchronous dependency failure.

Expected behavior:

- After a few failed calls the breaker opens and `POST /orders` returns 502 immediately instead of waiting for timeouts (compare the per-request seconds of the first and last attempts).
- `GET /products/{id}` for ids cached before the outage still returns 200; an uncached id fails.
- After `docker compose start catalog`, `POST /orders` returns 202 again once the breaker cooldown ends.

## Watching it live

`docker compose --profile obs up -d`, then open Grafana (`127.0.0.1:${GRAFANA_PORT:-3000}`, dashboard "Shop overview") to see `outbox_unpublished`, `circuit_breaker_state` and request rates move during a run. Traces: set `OTEL_EXPORTER_OTLP_ENDPOINT=http://jaeger:4318` in `.env`, recreate the Go services, open Jaeger on `127.0.0.1:${JAEGER_UI_PORT:-16686}`.

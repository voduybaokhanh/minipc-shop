# Benchmarks

Record only numbers you measured yourself. Never edit, round up or estimate a result.

## How to run

```sh
# stack up and seeded first (see repo README), then:
loadtest/run.sh phase1-monolith            # BASE_URL=http://localhost:8080, peak 50 VUs
loadtest/run.sh phase1-monolith http://localhost:8080 100   # optional: URL, peak VUs
```

Raw k6 summary is written to `loadtest/results/<label>.json`; keep it as evidence.
The script prints requests/min, p95 and error rate from that file.

## Rules

- Same machine, same VUs, same payment settings (`PAYMENT_FAIL_RATE`, `PAYMENT_LATENCY_MS`) when comparing labels.
- Run at least 3 times; record the median run, keep all JSON files.
- Note anything else running on the machine (the load generator shares the CPU).
- A failed threshold is a result: record it, do not rerun until it passes.

## Results

| Label              | Date       | Machine                                                     | VUs | req/min    | p95 (ms) | Error rate |
| ------------------ | ---------- | ----------------------------------------------------------- | --- | ---------- | -------- | ---------- |
| phase1-monolith    | 2026-12-01 | i3-7020U 4 threads, 11 GB, k6 + app + Postgres on same host | 30  | 86,459     | 44.9     | 0.00%      |
| phase1-monolith-r2 | 2026-12-01 | same                                                        | 30  | 87,566     | 44.4     | 0.00%      |
| phase1-monolith-r3 | 2026-12-01 | same                                                        | 30  | 86,850     | 45.2     | 0.00%      |
| **phase1 median**  | 2026-12-01 | same                                                        | 30  | **86,850** | **44.9** | 0.00%      |

Scenario: 70% browse (list + get product), 30% create order; `PAYMENT_FAIL_RATE=0`, `PAYMENT_LATENCY_MS=0`. Payment is simulated, so these numbers measure the app + Postgres, not a real gateway.

## Phase 2 (microservices)

```sh
# deploy/microservices/.env filled, `deploy/microservices/render-kong.sh` run, stack up and seeded, then:
JWT_SECRET=... loadtest/run-ms.sh phase2-ms          # via Kong, http://localhost:8088, 50 VUs
POLL_RATIO=0.2 JWT_SECRET=... loadtest/run-ms.sh phase2-ms http://localhost:8088 30
```

Not apples-to-apples with Phase 1: the monolith returns 201 after the full synchronous flow, the async API returns 202 `pending` and confirms later via events. Always report **both** `order_accept_ms` (time to 202) and `order_confirmed_ms` (POST until `GET /orders/{id}` says `confirmed`, sampled on `POLL_RATIO` of orders, default 10%) next to the Phase 1 p95; `order_confirmed_ms` is the closest to Phase 1's end-to-end order latency. A confirm timeout (10s) counts as an error. Raise Kong's `RATE_LIMIT_PER_MIN` before load tests, or 429s fail the run. Requests/min includes the extra polling GETs. The gateway adds a hop to every request.

| Label             | Date       | Machine                                                                                      | VUs | req/min    | p95 http (ms) | p95 order_accept_ms | p95 order_confirmed_ms | Error rate |
| ----------------- | ---------- | -------------------------------------------------------------------------------------------- | --- | ---------- | ------------- | ------------------- | ---------------------- | ---------- |
| phase2-ms-r1      | 2026-12-01 | i3-7020U 4 threads, 11 GB, k6 + Kong + 7 services + RabbitMQ + Redis + Postgres on same host | 30  | 29,248     | 29.1          | 50.4                | 4,224.2                | 0.00%      |
| phase2-ms-r2      | 2026-12-01 | same                                                                                         | 30  | 24,204     | 45.8          | 98.5                | 4,178.0                | 0.00%      |
| phase2-ms-r3      | 2026-12-01 | same                                                                                         | 30  | 28,272     | 28.4          | 52.4                | 3,196.9                | 0.00%      |
| **phase2 median** | 2026-12-01 | same                                                                                         | 30  | **28,272** | **29.1**      | **52.4**            | **4,178.0**            | 0.00%      |

### Reading the numbers (Phase 1 median vs Phase 2 median, same machine, 30 VUs)

|                      | Phase 1 monolith            | Phase 2 microservices                              |
| -------------------- | --------------------------- | -------------------------------------------------- |
| req/min              | 86,850                      | 28,272 (about 3x lower)                            |
| p95 of a request     | 44.9 ms (order = full flow) | 29.1 ms (all requests), 52.4 ms to accept an order |
| p95 order end to end | 44.9 ms                     | 4,178 ms until `confirmed`                         |

Phase 2 is **slower on this machine**, not faster. Measured while the load ran (one sample, 30 VUs): the load average was 17 on 4 threads, Kong used about 73% CPU, Postgres 55%, k6 34%, RabbitMQ 29%. The RabbitMQ queues were empty (0 to 1 message each), so the consumers were keeping up and the delay is CPU contention, not a backlog. Idle, a single order reaches `confirmed` in about 0.3 s (smoke test).

Why it is slower, from the design:

- One order is now several transactions in four databases (order + outbox, inventory + inbox + outbox, payment + inbox + outbox, order + inbox + outbox) instead of one process doing in-memory calls.
- Every request goes through Kong (JWT check and rate limit) and a network hop.
- The outbox relay polls every 200 ms, so each of the three hops can add up to 200 ms even with no load.
- The whole stack, the gateway and the load generator share 4 threads. Splitting services only pays off when they get their own CPUs.

What this does show: a failing or slow payment no longer blocks the order API (orders are accepted in about 52 ms p95), and a failed payment releases the stock (tested). What it does not show: higher throughput.

## Phase 3 (microservices + metrics + tracing + Prometheus/Grafana/Jaeger running)

Same machine, same 30 VUs, same scenario as Phase 2. Differences: every Go service exports Prometheus metrics and OpenTelemetry traces (`OTEL_EXPORTER_OTLP_ENDPOINT` set), the order service calls catalog through retry plus circuit breaker, and the `obs` profile (Prometheus, Grafana, Jaeger) was running on the same 4 threads.

| Label             | Date       | VUs | req/min    | p95 http (ms) | p95 order_accept_ms | p95 order_confirmed_ms | Error rate |
| ----------------- | ---------- | --- | ---------- | ------------- | ------------------- | ---------------------- | ---------- |
| phase3-obs-r1     | 2026-12-01 | 30  | 25,664     | 41.6          | 75.9                | 4,001.0                | 0.00%      |
| phase3-obs-r2     | 2026-12-01 | 30  | 27,766     | 32.4          | 58.2                | 4,099.0                | 0.00%      |
| phase3-obs-r3     | 2026-12-01 | 30  | 22,736     | 60.3          | 132.4               | 5,094.9                | 0.00%      |
| **phase3 median** | 2026-12-01 | 30  | **25,664** | **41.6**      | **75.9**            | **4,099.0**            | 0.00%      |

| Median                   | Phase 1 monolith | Phase 2 | Phase 3 (obs on) |
| ------------------------ | ---------------- | ------- | ---------------- |
| req/min                  | 86,850           | 28,272  | 25,664           |
| p95 order accepted (ms)  | 44.9 (full flow) | 52.4    | 75.9             |
| p95 order confirmed (ms) | 44.9 (full flow) | 4,178   | 4,099            |

Observability costs about 9% of throughput on this machine and about 45% on the accept latency, but the three runs spread widely (run 3 is noisy: 22,736 req/min, accept p95 132 ms), so treat the overhead as a rough range, not a precise figure. The confirm time did not change: it is dominated by CPU contention, not by the added instrumentation.

Resilience results (not throughput) are in `docs/chaos/`: with inventory stopped for 30 s the API accepted 131 of 131 orders and all 131 reached `confirmed` 7 s after restart; with catalog stopped the circuit breaker turned 0.2 s failures into 2 ms fast failures.

## Phase 4 (same services on a k3s cluster)

Run on a single-node k3s cluster created with k3d (k3s v1.35.5 inside Docker) on the same i3 machine, through the k3s Traefik ingress then Kong. It is NOT the Mini PC and not bare-metal k3s: the cluster itself runs inside Docker on the same 4 threads, so the container and network layers stack on top of Phase 2. Tracing and the obs profile were off; metrics were on. Same scenario, 30 VUs.

| Label             | Date       | VUs | req/min    | p95 http (ms) | p95 order_accept_ms | p95 order_confirmed_ms | Error rate |
| ----------------- | ---------- | --- | ---------- | ------------- | ------------------- | ---------------------- | ---------- |
| phase4-k3s-r1     | 2026-12-01 | 30  | 17,622     | 90.3          | 147.9               | 6,377.2                | 0.02%      |
| phase4-k3s-r2     | 2026-12-01 | 30  | 19,713     | 72.4          | 123.8               | 5,581.1                | 0.00%      |
| phase4-k3s-r3     | 2026-12-01 | 30  | 17,688     | 89.0          | 175.2               | 5,118.9                | 0.00%      |
| **phase4 median** | 2026-12-01 | 30  | **17,688** | **89.0**      | **147.9**           | **5,581.1**            | 0.00%      |

| Median                   | Phase 1 monolith | Phase 2 compose | Phase 4 k3s (k3d) |
| ------------------------ | ---------------- | --------------- | ----------------- |
| req/min                  | 86,850           | 28,272          | 17,688            |
| p95 order accepted (ms)  | 44.9 (full flow) | 52.4            | 147.9             |
| p95 order confirmed (ms) | 44.9 (full flow) | 4,178           | 5,581             |

Throughput fell again, about 37% below Phase 2, with no code change: the extra cost is the cluster layers (k3s control plane and containerd inside Docker, Traefik hop, overlay network, pod CPU scheduling) competing for the same 4 threads. No pod restarted during the load and none was OOM-killed under the 96 Mi limits. Each Go pod restarted 4 times at startup because the manifests have no wait-for-Postgres step; they settle on their own after about 2 minutes.

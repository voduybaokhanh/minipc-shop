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

| Label | Date | Machine | VUs | req/min | p95 (ms) | Error rate |
| ----- | ---- | ------- | --- | ------- | -------- | ---------- |
| phase1-monolith    | 2026-12-01 | i3-7020U 4 threads, 11 GB, k6 + app + Postgres on same host | 30 | 86,459 | 44.9 | 0.00% |
| phase1-monolith-r2 | 2026-12-01 | same | 30 | 87,566 | 44.4 | 0.00% |
| phase1-monolith-r3 | 2026-12-01 | same | 30 | 86,850 | 45.2 | 0.00% |
| **phase1 median**  | 2026-12-01 | same | 30 | **86,850** | **44.9** | 0.00% |

Scenario: 70% browse (list + get product), 30% create order; `PAYMENT_FAIL_RATE=0`, `PAYMENT_LATENCY_MS=0`. Payment is simulated, so these numbers measure the app + Postgres, not a real gateway.

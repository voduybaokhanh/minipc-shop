# Chaos: catalog down (2026-12-01T08:10:12Z)
- before: GET /products/mp-001 = 200
## During outage
- POST /orders, 15 sequential (status, seconds):
    #1: 502 0.196837
    #2: 502 0.226721
    #3: 502 0.204223
    #4: 502 0.272125
    #5: 502 0.173227
    #6: 502 0.001946
    #7: 502 0.002103
    #8: 502 0.001949
    #9: 502 0.002403
    #10: 502 0.001973
    #11: 502 0.001928
    #12: 502 0.001863
    #13: 502 0.001968
    #14: 502 0.001929
    #15: 502 0.001910
- cached ids (mp-001..003): 502 502 502 
- uncached id (mp-019): 000
## Recovery
- POST /orders accepted again after 0s (incl. container start)
RESULT: recovered

## Reading (added by hand after the run)

- Circuit breaker works: the first 5 failed orders took about 0.2 s each (3 attempts with backoff), then the breaker opened and the rest failed in about 2 ms with 502 `upstream_unavailable`. No thread or connection piles up on a dead catalog.
- The expectation in the script that already-cached products stay readable was wrong: the Redis cache sits behind the catalog service (cache-aside inside it), so when catalog is down `/products/*` returns 502 even for cached ids. Serving from cache while catalog is down would need the cache in front of it (gateway or client side); not built.
- `uncached id (mp-019): 000` means curl got no HTTP response at all. The cause was not investigated, so it is not explained here.
- "accepted again after 0s": the first order after `docker compose start catalog` was accepted immediately. The breaker had been open for more than its 10 s timeout by then, so the half-open probe succeeded.

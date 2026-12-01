# Chaos: inventory down (2026-12-01T08:09:21Z)
- baseline: 20/20 confirmed
## During outage (30s)
- orders sent: 131, accepted (202): 131, non-202: 0
- accept latency: p95=8ms max=102ms
- /products success: 30/30
- accepted orders still pending: 131/131
- inventory queue at outage:
    inventory.q	131
    inventory.q.dead	0
## After restart
- time to drain: 7s (includes container start + poll granularity)
- final status counts:
    131 confirmed
- inventory queue after drain:
    inventory.q	0
    inventory.q.dead	0
RESULT: PASS

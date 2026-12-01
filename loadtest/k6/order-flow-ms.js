import http from "k6/http";
import { check, sleep } from "k6";
import { Rate, Trend, Counter } from "k6/metrics";

// Same 70/30 browse/order mix as order-flow.js, through the Kong gateway.
// POST /orders answers 202 (pending); a POLL_RATIO fraction of orders is polled until confirmed.
const BASE_URL = __ENV.BASE_URL || "http://localhost:8088";
const PEAK_VUS = parseInt(__ENV.PEAK_VUS || "50", 10);
const POLL_RATIO = parseFloat(__ENV.POLL_RATIO || "0.1");
const TOKEN = __ENV.TOKEN;
if (!TOKEN) throw new Error("TOKEN env required (scripts/mint-jwt.sh)");

const errors = new Rate("app_errors");
const orderAccept = new Trend("order_accept_ms", true);
const orderConfirmed = new Trend("order_confirmed_ms", true);
const ordersFailed = new Counter("orders_failed_final"); // saga ended "failed" (e.g. payment simulator): outcome, not an error

export const options = {
  scenarios: {
    shop: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "30s", target: Math.ceil(PEAK_VUS / 2) },
        { duration: "1m", target: PEAK_VUS },
        { duration: "30s", target: 0 },
      ],
    },
  },
  thresholds: {
    http_req_duration: ["p(95)<500"],
    app_errors: ["rate<0.01"],
  },
};

const auth = { Authorization: `Bearer ${TOKEN}` };
const jsonAuth = { headers: { ...auth, "Content-Type": "application/json" } };

// Seeded IDs mp-001..mp-020. mp-020 has 5 units: excluded from random picks.
const pid = () =>
  `mp-${String(1 + Math.floor(Math.random() * 19)).padStart(3, "0")}`;

// Polls every 100ms, up to 10s. Returns elapsed ms on "confirmed", -1 on "failed", null on timeout.
function waitConfirmed(id, startedAt) {
  while (Date.now() - startedAt < 10000) {
    const r = http.get(`${BASE_URL}/orders/${id}`, {
      headers: auth,
      tags: { name: "GET /orders/{id}" },
    });
    if (r.status === 200) {
      const status = r.json("data.status");
      if (status === "confirmed") return Date.now() - startedAt;
      if (status === "failed") return -1;
    }
    sleep(0.1);
  }
  return null;
}

export default function () {
  if (Math.random() < 0.7) {
    const list = http.get(`${BASE_URL}/products`);
    errors.add(
      !check(list, {
        "list 200 + data": (r) =>
          r.status === 200 && Array.isArray(r.json("data")),
      }),
    );
    const one = http.get(`${BASE_URL}/products/${pid()}`);
    errors.add(
      !check(one, {
        "product 200 + data": (r) => r.status === 200 && !!r.json("data.id"),
      }),
    );
    return;
  }
  const body = JSON.stringify({
    customerId: `cust-${__VU}`,
    idempotencyKey: `k6-${__VU}-${__ITER}-${Date.now()}`,
    items: [{ productId: pid(), quantity: 1 + Math.floor(Math.random() * 3) }],
  });
  const startedAt = Date.now();
  const res = http.post(`${BASE_URL}/orders`, body, jsonAuth);
  const accepted = check(res, {
    "order 202 + data": (r) => r.status === 202 && !!r.json("data.id"),
  });
  errors.add(!accepted);
  if (!accepted) return;
  orderAccept.add(res.timings.duration);

  if (Math.random() >= POLL_RATIO) return;
  const elapsed = waitConfirmed(res.json("data.id"), startedAt);
  if (elapsed === null)
    errors.add(true); // timeout counts as an error
  else if (elapsed < 0) ordersFailed.add(1);
  else orderConfirmed.add(elapsed);
}

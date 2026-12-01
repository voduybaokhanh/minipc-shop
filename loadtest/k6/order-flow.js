import http from "k6/http";
import { check } from "k6";
import { Rate } from "k6/metrics";

const BASE_URL = __ENV.BASE_URL || "http://localhost:8080";
const PEAK_VUS = parseInt(__ENV.PEAK_VUS || "50", 10);
const errors = new Rate("app_errors");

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

// Seeded IDs mp-001..mp-020 (docs/seed.md). mp-020 has 5 units: excluded from random picks.
const pid = () =>
  `mp-${String(1 + Math.floor(Math.random() * 19)).padStart(3, "0")}`;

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
  const res = http.post(`${BASE_URL}/orders`, body, {
    headers: { "Content-Type": "application/json" },
  });
  // 402 is a legitimate outcome when the payment simulator fails on purpose; anything else non-201 is an error.
  errors.add(
    !check(res, {
      "order 201 + data": (r) => r.status === 201 && !!r.json("data.id"),
    }) && res.status !== 402,
  );
}

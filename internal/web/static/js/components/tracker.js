// Order tracker: a four-step saga stepper driven by live SSE events, with polling as a fallback.
import { h } from "../dom.js";
import { getOrder, getOrderEvents, describeError } from "../api.js";
import { stream } from "../stream.js";
import { on } from "../store.js";
import { eventTime, formatMs, detailText } from "../format.js";
import { traceLink } from "./tracelink.js";
import { icon } from "./icons.js";

const POLL_MS = 1000;
const POLL_MAX = 20;

// Pure: turns the events seen for one order (plus the polled order record) into stepper state.
export function deriveSteps(events, order) {
  const by = (t) => events.find((e) => e.type === t);
  const created = by("OrderCreated");
  const reserved = by("StockReserved");
  const rejected = by("StockRejected");
  const paid = by("PaymentSucceeded");
  const payFail = by("PaymentFailed");
  const confirmed = by("OrderConfirmed");
  const failed = by("OrderFailed");

  let status = "pending";
  if (confirmed || order?.status === "confirmed") status = "confirmed";
  else if (failed || rejected || payFail || order?.status === "failed")
    status = "failed";

  const times = events.map(eventTime);
  const base = created
    ? eventTime(created)
    : times.length
      ? Math.min(...times)
      : null;
  const delta = (e) => (e && base != null ? eventTime(e) - base : null);

  const stock = reserved
    ? "ok"
    : rejected
      ? "fail"
      : status === "confirmed"
        ? "ok"
        : status === "failed"
          ? "skip"
          : "wait";
  const payment = paid
    ? "ok"
    : payFail
      ? "fail"
      : rejected
        ? "skip"
        : status === "confirmed"
          ? "ok"
          : status === "failed"
            ? "skip"
            : "wait";
  const steps = [
    {
      key: "accepted",
      title: "Order accepted",
      state: created || order ? "ok" : "wait",
      ev: created,
    },
    {
      key: "stock",
      title: rejected ? "Stock rejected" : "Stock reserved",
      state: stock,
      ev: reserved ?? rejected,
    },
    {
      key: "payment",
      title: payFail ? "Payment failed" : "Payment",
      state: payment,
      ev: paid ?? payFail,
    },
    {
      key: "final",
      title: status === "failed" ? "Order failed" : "Order confirmed",
      state:
        status === "confirmed" ? "ok" : status === "failed" ? "fail" : "wait",
      ev: confirmed ?? failed,
    },
  ];
  if (status === "pending") {
    const next = steps.find((s) => s.state === "wait");
    if (next) next.state = "active";
  }
  for (const s of steps) s.delta = delta(s.ev);

  const reason =
    detailText(rejected?.detail) ||
    detailText(payFail?.detail) ||
    detailText(failed?.detail) ||
    order?.failReason ||
    "";
  return {
    steps,
    status,
    reason,
    compensated: Boolean(payFail && reserved),
    total: confirmed ? delta(confirmed) : failed ? delta(failed) : null,
  };
}

const STATE_TEXT = {
  ok: "done",
  fail: "failed",
  active: "in progress",
  wait: "waiting",
  skip: "skipped",
};

export function createTracker(orderId) {
  const events = new Map();
  let order = null;
  let fetchError = null;
  let timedOut = false;
  let stopped = false;

  const el = h("section", {
    class: "tracker",
    "aria-label": `Order ${orderId} progress`,
  });
  const banner = h("div", { class: "tracker__banner", role: "status" });
  const list = h("ol", { class: "steps" });
  const extra = h("div", { class: "tracker__extra" });
  el.append(banner, list, extra);

  const add = (e) => {
    if (e.orderId === orderId && e.id && !events.has(e.id)) events.set(e.id, e);
  };
  stream.forOrder(orderId).forEach(add);

  const unsubEvent = stream.onEvent((e) => {
    if (e.orderId !== orderId) return;
    add(e);
    render();
  });
  const unsubConfig = on("config", render);

  function render() {
    const list_ = [...events.values()].sort(
      (a, b) => eventTime(a) - eventTime(b),
    );
    const d = deriveSteps(list_, order);
    const tone =
      d.status === "confirmed"
        ? "ok"
        : d.status === "failed"
          ? "fail"
          : "pending";
    banner.className = `tracker__banner tracker__banner--${tone}`;
    banner.replaceChildren(
      icon(
        d.status === "confirmed"
          ? "check"
          : d.status === "failed"
            ? "alert"
            : "pulse",
        20,
      ),
      h("span", { text: bannerText(d) }),
    );

    list.replaceChildren(
      ...d.steps.map((s) => {
        const link = s.ev ? traceLink(s.ev.traceId) : null;
        const sub = s.ev
          ? [
              s.ev.type,
              s.delta != null
                ? `+${formatMs(s.delta)} since OrderCreated`
                : null,
            ]
              .filter(Boolean)
              .join(" · ")
          : s.state === "skip"
            ? "Not reached"
            : s.state === "active"
              ? "In progress..."
              : "Waiting";
        return h(
          "li",
          {
            class: `step step--${s.state}`,
            "aria-label": `${s.title}: ${STATE_TEXT[s.state]}`,
          },
          h(
            "span",
            { class: "step__marker", "aria-hidden": "true" },
            s.state === "ok"
              ? icon("check", 16)
              : s.state === "fail"
                ? icon("close", 16)
                : s.state === "active"
                  ? h("span", { class: "step__pulse" })
                  : "",
          ),
          h(
            "div",
            { class: "step__body" },
            h("p", { class: "step__title", text: s.title }),
            h("p", { class: "step__sub mono", text: sub }),
            s.state === "fail" &&
              s.ev &&
              detailText(s.ev.detail) &&
              h("p", { class: "step__reason", text: detailText(s.ev.detail) }),
            link,
          ),
        );
      }),
    );

    extra.replaceChildren(
      d.status === "failed" &&
        d.reason &&
        h(
          "div",
          { class: "notice notice--error" },
          h("span", null, h("strong", { text: "Why it failed: " }), d.reason),
        ),
      d.compensated &&
        h(
          "div",
          { class: "notice notice--info" },
          "Compensation ran: the stock reserved for this order was released after the payment failure.",
        ),
      fetchError &&
        d.status === "pending" &&
        h("div", {
          class: "notice notice--warn",
          role: "status",
          text: `Could not read order status: ${fetchError}`,
        }),
      timedOut &&
        d.status === "pending" &&
        h("div", {
          class: "notice notice--warn",
          role: "status",
          text: "Still pending after 20 s. Check the Live system tab to see where the saga is stuck.",
        }),
    );
  }

  function bannerText(d) {
    if (d.status === "confirmed")
      return d.total != null
        ? `Confirmed in ${formatMs(d.total)}.`
        : "Order confirmed.";
    if (d.status === "failed")
      return d.total != null
        ? `Order failed after ${formatMs(d.total)}.`
        : "Order failed.";
    return "Waiting for the next saga event...";
  }

  async function poll() {
    // Initial fill from the history endpoint, then poll the order record only while no events arrive.
    try {
      ((await getOrderEvents(orderId)) ?? []).forEach(add);
    } catch (err) {
      fetchError = describeError(err);
    }
    render();
    for (let i = 0; i < POLL_MAX && !stopped; i++) {
      if (events.size) {
        if (hasTerminal()) return;
      } else {
        try {
          order = await getOrder(orderId);
          fetchError = null;
          if (order.status !== "pending") {
            render();
            return;
          }
        } catch (err) {
          fetchError = describeError(err);
        }
        render();
      }
      await new Promise((r) => setTimeout(r, POLL_MS));
    }
    if (!stopped && !hasTerminal()) {
      timedOut = true;
      render();
    }
  }

  const hasTerminal = () =>
    [...events.values()].some(
      (e) => e.type === "OrderConfirmed" || e.type === "OrderFailed",
    ) ||
    (order && order.status !== "pending");

  render();
  poll();

  return {
    el,
    destroy() {
      stopped = true;
      unsubEvent();
      unsubConfig();
    },
  };
}

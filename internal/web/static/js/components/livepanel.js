// Live system panel: connection state, counters, swimlane and event log. Used full-size and as the compact dock.
import { h, rafBatch } from "../dom.js";
import { stream, STATE_LABEL } from "../stream.js";
import { createSwimlane } from "./swimlane.js";
import { createEventLog } from "./eventlog.js";

export function createLivePanel({ compact = false } = {}) {
  const swim = createSwimlane({ columns: compact ? 12 : 24 });
  const log = createEventLog({ max: compact ? 40 : 200 });

  const dot = h("span", { class: "conn-dot", "aria-hidden": "true" });
  const connText = h("span", { text: STATE_LABEL[stream.getState()] });
  const conn = h("p", { class: "lp-conn", role: "status" }, dot, connText);
  const counters = {
    rate: h("dd", { class: "mono", text: "0" }),
    confirmed: h("dd", { class: "mono", text: "0" }),
    failed: h("dd", { class: "mono", text: "0" }),
  };
  const stat = (label, dd, tone) =>
    h(
      "div",
      { class: `lp-stat${tone ? ` lp-stat--${tone}` : ""}` },
      h("dt", { text: label }),
      dd,
    );

  const el = h(
    "div",
    { class: `livepanel${compact ? " livepanel--compact" : ""}` },
    h(
      "div",
      { class: "lp-top" },
      conn,
      h(
        "dl",
        { class: "lp-stats" },
        stat("Events / min", counters.rate),
        stat("Orders confirmed", counters.confirmed, "ok"),
        stat("Orders failed", counters.failed, "fail"),
      ),
    ),
    swim.el,
    log.el,
  );

  const paintState = (s) => {
    dot.className = `conn-dot conn-dot--${s}`;
    connText.textContent =
      s === "connected"
        ? "Connected to event stream"
        : s === "reconnecting"
          ? "Reconnecting to event stream..."
          : "Connecting...";
  };
  const paintCounts = () => {
    const hist = stream.getHistory();
    const cutoff = Date.now() - 60000;
    counters.rate.textContent = String(
      hist.filter((e) => e.rx > cutoff).length,
    );
    counters.confirmed.textContent = String(
      hist.filter((e) => e.type === "OrderConfirmed").length,
    );
    counters.failed.textContent = String(
      hist.filter((e) => e.type === "OrderFailed").length,
    );
  };
  const paintSwim = rafBatch(() => swim.render(stream.getHistory()));

  paintState(stream.getState());
  paintCounts();
  swim.render(stream.getHistory());
  log.backfill(stream.getHistory());

  const unsubs = [
    stream.onState(paintState),
    stream.onEvent((e) => {
      log.push(e);
      paintSwim();
      paintCounts();
    }),
  ];
  // Refreshes the rolling events-per-minute figure while idle.
  const timer = setInterval(paintCounts, 2000);

  return {
    el,
    destroy() {
      unsubs.forEach((u) => u());
      clearInterval(timer);
    },
  };
}

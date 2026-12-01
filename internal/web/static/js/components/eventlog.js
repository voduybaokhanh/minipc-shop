// Auto-scrolling event log (aria-live=polite) with pause/resume and a row cap.
import { h, rafBatch } from "../dom.js";
import { metaFor } from "../eventmeta.js";
import { clockTime, eventTime, shortId, detailText } from "../format.js";
import { traceLink } from "./tracelink.js";
import { icon } from "./icons.js";

function row(e) {
  const m = metaFor(e.type);
  return h(
    "li",
    { class: "log-row" },
    h("time", { class: "log-row__time mono", text: clockTime(eventTime(e)) }),
    h(
      "span",
      { class: `log-row__type log-row__type--${m.tone}` },
      h("span", { "aria-hidden": "true", text: m.glyph }),
      ` ${e.type}`,
    ),
    h("span", {
      class: "log-row__order mono",
      text: `order ${shortId(e.orderId)}`,
    }),
    h("span", { class: "log-row__detail", text: detailText(e.detail) }),
    traceLink(e.traceId),
  );
}

export function createEventLog({ max = 200 } = {}) {
  let paused = false;
  let queue = [];
  const list = h("ol", {
    class: "log__list",
    role: "log",
    "aria-live": "polite",
    "aria-relevant": "additions",
    "aria-label": "Event log",
    tabindex: "0",
  });
  const count = h("span", { class: "log__count mono" });
  const pauseBtn = h("button", {
    class: "btn btn--sm",
    type: "button",
    "aria-pressed": "false",
    on: { click: toggle },
  });
  const el = h(
    "section",
    { class: "log", "aria-label": "Event log" },
    h(
      "div",
      { class: "log__bar" },
      h("h3", { text: "Event log" }),
      count,
      pauseBtn,
    ),
    list,
  );

  const flush = rafBatch(() => {
    if (paused || !queue.length) return;
    const stick = list.scrollTop + list.clientHeight >= list.scrollHeight - 24;
    const frag = document.createDocumentFragment();
    for (const e of queue.slice(-max)) frag.append(row(e));
    queue = [];
    list.append(frag);
    while (list.children.length > max) list.firstElementChild.remove();
    if (stick) list.scrollTop = list.scrollHeight;
    paintBar();
  });

  function paintBar() {
    count.textContent = `${list.children.length} shown${paused && queue.length ? `, ${queue.length} held` : ""}`;
    pauseBtn.replaceChildren(
      icon(paused ? "play" : "pause", 14),
      paused
        ? queue.length
          ? `Resume (${queue.length} new)`
          : "Resume"
        : "Pause",
    );
    pauseBtn.setAttribute("aria-pressed", String(paused));
  }

  function toggle() {
    paused = !paused;
    paintBar();
    if (!paused) flush();
  }

  paintBar();
  return {
    el,
    // Backfill is rendered with aria-busy so the replayed history is not announced row by row.
    backfill(events) {
      list.setAttribute("aria-busy", "true");
      queue = events.slice();
      flush();
      requestAnimationFrame(() =>
        requestAnimationFrame(() => list.setAttribute("aria-busy", "false")),
      );
    },
    push(e) {
      queue.push(e);
      if (paused) paintBar();
      else flush();
    },
  };
}

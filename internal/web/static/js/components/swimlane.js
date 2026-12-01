// Swimlane diagram as a CSS grid: one row per service lane, one column per recent event.
import { h } from "../dom.js";
import { LANES, metaFor } from "../eventmeta.js";
import { clockTime, eventTime, shortId, detailText } from "../format.js";

export function createSwimlane({ columns = 24 } = {}) {
  const el = h("figure", { class: "swimlane" });
  const grid = h("div", { class: "swimlane__grid", "aria-hidden": "true" });
  grid.style.setProperty("--cols", columns);
  el.append(
    h("div", { class: "swimlane__scroll" }, grid),
    h("figcaption", {
      class: "swimlane__cap",
      text: "Newest event on the right. Hollow dots in the notification lane are inferred from OrderConfirmed / OrderFailed. The event log has the same data as text.",
    }),
  );

  function dot(e, lane, col, derived) {
    const m = metaFor(e.type);
    const d = h(
      "span",
      {
        class: `sl-dot sl-dot--${m.tone} sl-lane-${lane}${derived ? " is-derived" : ""}${Date.now() - e.rx < 700 ? " is-new" : ""}`,
        title: `${m.label}${derived ? " (notification inferred)" : ""}\norder ${shortId(e.orderId)} at ${clockTime(eventTime(e))}${detailText(e.detail) ? `\n${detailText(e.detail)}` : ""}`,
      },
      h("span", { class: "sl-dot__glyph", text: derived ? "" : m.glyph }),
      h("span", {
        class: "sl-dot__order",
        text: shortId(e.orderId).slice(0, 4),
      }),
    );
    d.style.setProperty("--col", col);
    return d;
  }

  function render(events) {
    const shown = events.slice(-columns);
    const nodes = LANES.map((name, i) =>
      h(
        "div",
        { class: `sl-lane sl-lane--${i}` },
        h("span", { class: "sl-lane__name", text: name }),
      ),
    );
    shown.forEach((e, idx) => {
      const lane = metaFor(e.type).lane;
      nodes.push(dot(e, lane, idx + 1, false));
      if (e.type === "OrderConfirmed" || e.type === "OrderFailed")
        nodes.push(dot(e, 3, idx + 1, true));
    });
    grid.replaceChildren(...nodes);
  }

  return { el, render };
}

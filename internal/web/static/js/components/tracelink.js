import { h } from "../dom.js";
import { getConfig } from "../store.js";
import { icon } from "./icons.js";

// "Open trace" link, or null when Jaeger is not configured or the event has no trace id.
export function traceLink(traceId, { label = "Open trace" } = {}) {
  const base = getConfig().jaegerUrl;
  if (!base || !traceId) return null;
  return h(
    "a",
    {
      class: "trace-link",
      href: `${base.replace(/\/+$/, "")}/trace/${encodeURIComponent(traceId)}`,
      target: "_blank",
      rel: "noopener",
    },
    label,
    icon("external", 12),
    h("span", { class: "sr-only", text: " (opens in a new tab)" }),
  );
}

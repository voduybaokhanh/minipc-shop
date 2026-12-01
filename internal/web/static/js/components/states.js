// Shared empty / error / loading blocks.
import { h } from "../dom.js";
import { icon } from "./icons.js";

export function emptyState({ title, message, actionLabel, onAction }) {
  return h(
    "div",
    { class: "state", role: "status" },
    h("p", { class: "state__title", text: title }),
    message && h("p", { class: "state__text", text: message }),
    actionLabel &&
      h(
        "button",
        { class: "btn", type: "button", on: { click: onAction } },
        actionLabel,
      ),
  );
}

export function errorState({
  title = "Something went wrong",
  message,
  actionLabel = "Try again",
  onRetry,
}) {
  return h(
    "div",
    { class: "state state--error", role: "alert" },
    icon("alert", 28),
    h("p", { class: "state__title", text: title }),
    message && h("p", { class: "state__text", text: message }),
    onRetry &&
      h(
        "button",
        { class: "btn", type: "button", on: { click: onRetry } },
        icon("refresh", 16),
        actionLabel,
      ),
  );
}

export function skeletonCards(n = 8) {
  return Array.from({ length: n }, () =>
    h("li", { class: "skeleton product-skel", "aria-hidden": "true" }),
  );
}

// Static explainer of the saga: happy path plus the two failure branches.
import { h } from "../dom.js";

const node = (text, tone = "") =>
  h("li", { class: `saga__node${tone ? ` saga__node--${tone}` : ""}`, text });

export function sagaFlow() {
  return h(
    "div",
    { class: "saga" },
    h("p", { class: "saga__label", text: "Happy path" }),
    h(
      "ol",
      { class: "saga__row", "aria-label": "Happy path" },
      node("OrderCreated", "info"),
      node("StockReserved", "ok"),
      node("PaymentSucceeded", "ok"),
      node("OrderConfirmed", "ok"),
    ),
    h("p", { class: "saga__label", text: "Out of stock" }),
    h(
      "ol",
      { class: "saga__row", "aria-label": "Out of stock path" },
      node("OrderCreated", "info"),
      node("StockRejected", "fail"),
      node("OrderFailed", "fail"),
    ),
    h("p", {
      class: "saga__label",
      text: "Payment declined (compensation releases stock)",
    }),
    h(
      "ol",
      { class: "saga__row", "aria-label": "Payment failure path" },
      node("OrderCreated", "info"),
      node("StockReserved", "ok"),
      node("PaymentFailed", "fail"),
      node("stock released", "warn"),
      node("OrderFailed", "fail"),
    ),
  );
}

import { h } from "../dom.js";
import { on, getOrders, clearOrders } from "../store.js";
import { money, shortId, dateTime, plural } from "../format.js";
import { createTracker } from "../components/tracker.js";
import { emptyState } from "../components/states.js";

const STATUS_PILL = {
  pending: "pill--pending",
  confirmed: "pill--ok",
  failed: "pill--fail",
};

export const ordersView = {
  mount(container) {
    const list = h("ul", { class: "orders" });
    const clear = h("button", {
      class: "btn btn--ghost",
      type: "button",
      text: "Clear history",
      on: { click: clearOrders },
    });

    function render() {
      const orders = getOrders();
      clear.hidden = !orders.length;
      if (!orders.length) {
        list.replaceChildren(
          h(
            "li",
            null,
            emptyState({
              title: "No orders yet",
              message: "Orders you place in this browser show up here.",
              actionLabel: "Browse the shop",
              onAction: () => {
                location.hash = "#/";
              },
            }),
          ),
        );
        return;
      }
      list.replaceChildren(
        ...orders.map((o) =>
          h(
            "li",
            { class: "orders__item" },
            h(
              "a",
              { class: "orders__link", href: `#/order/${o.id}` },
              h("span", {
                class: "orders__id mono",
                text: `#${shortId(o.id)}`,
              }),
              h("span", {
                class: "orders__meta",
                text: `${dateTime(o.createdAt)} · ${plural(
                  (o.items ?? []).reduce((n, i) => n + i.quantity, 0),
                  "item",
                )}`,
              }),
              h("span", {
                class: "orders__total mono",
                text: money(o.totalCents),
              }),
              h("span", {
                class: `pill ${STATUS_PILL[o.status] ?? "pill--pending"}`,
                text: o.status,
              }),
            ),
          ),
        ),
      );
    }

    container.append(
      h(
        "div",
        { class: "container page" },
        h(
          "header",
          { class: "page__head" },
          h("p", { class: "eyebrow", text: "History" }),
          h("h1", { text: "Recent orders" }),
          h("p", {
            class: "page__lede",
            text: "Stored in this browser only. Select an order to replay its saga.",
          }),
        ),
        clear,
        list,
      ),
    );

    render();
    return { title: "Orders", destroy: on("orders", render) };
  },
};

export const orderDetailView = {
  mount(container, { id }) {
    const tracker = createTracker(id);
    container.append(
      h(
        "div",
        { class: "container page" },
        h(
          "header",
          { class: "page__head" },
          h(
            "p",
            { class: "eyebrow" },
            h("a", { href: "#/orders", text: "Orders" }),
            " / ",
            h("span", { class: "mono", text: shortId(id) }),
          ),
          h("h1", { text: "Order tracker" }),
          h("p", { class: "page__lede mono", text: id }),
        ),
        tracker.el,
        h(
          "p",
          null,
          h("a", {
            class: "btn",
            href: "#/live",
            text: "See it in the live system",
          }),
        ),
      ),
    );
    return { title: `Order ${shortId(id)}`, destroy: () => tracker.destroy() };
  },
};

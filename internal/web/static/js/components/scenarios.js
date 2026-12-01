// One-click demo scenarios that exercise the interesting saga paths.
import { h } from "../dom.js";
import { describeError } from "../api.js";
import { loadProducts, OUT_OF_STOCK_ID, OUT_OF_STOCK_QTY } from "../catalog.js";
import { placeOrder } from "../orders.js";
import { guestName } from "../store.js";
import { uuid, pickRandom, shortId } from "../format.js";
import { icon } from "./icons.js";

const BURST = 10;

export function createScenarios() {
  let busy = false;
  const status = h("div", { class: "scn__status", "aria-live": "polite" });
  const buttons = [];

  async function order(items) {
    return placeOrder({
      customerId: guestName(),
      items,
      idempotencyKey: uuid(),
    });
  }

  async function randomItem() {
    const products = (await loadProducts()).filter(
      (p) => p.id !== OUT_OF_STOCK_ID,
    );
    if (!products.length)
      throw new Error("No products are available to order.");
    return { productId: pickRandom(products).id, quantity: 1 };
  }

  const scenarios = [
    {
      label: "Place a normal order",
      hint: "Happy path",
      run: async () => {
        const o = await order([await randomItem()]);
        return [`Order ${shortId(o.id)} placed.`, o.id];
      },
    },
    {
      label: "Out of stock order",
      hint: `${OUT_OF_STOCK_ID} × ${OUT_OF_STOCK_QTY}`,
      run: async () => {
        const o = await order([
          { productId: OUT_OF_STOCK_ID, quantity: OUT_OF_STOCK_QTY },
        ]);
        return [
          `Order ${shortId(o.id)} placed. Inventory should reject it.`,
          o.id,
        ];
      },
    },
    {
      label: `Burst of ${BURST} orders`,
      hint: "Sequential, unique keys",
      run: async () => {
        let ok = 0;
        let lastError = null;
        for (let i = 1; i <= BURST; i++) {
          setStatus("info", `Placing order ${i} of ${BURST}...`);
          try {
            await order([await randomItem()]);
            ok++;
          } catch (err) {
            lastError = err;
          }
        }
        if (lastError)
          throw new Error(
            `${ok} of ${BURST} orders placed. Last error: ${describeError(lastError)}`,
          );
        return [`${BURST} orders placed.`, null];
      },
    },
  ];

  function setStatus(kind, text, orderId) {
    status.replaceChildren(
      text
        ? h(
            "div",
            {
              class: `notice notice--${kind}`,
              role: kind === "error" ? "alert" : null,
            },
            h("span", { text }),
            orderId && h("a", { href: `#/order/${orderId}`, text: "Track it" }),
          )
        : "",
    );
  }

  async function run(s) {
    if (busy) return;
    busy = true;
    buttons.forEach((b) => {
      b.disabled = true;
    });
    setStatus("info", "Placing order...");
    try {
      const [msg, id] = await s.run();
      setStatus("ok", msg, id);
    } catch (err) {
      setStatus("error", describeError(err));
    } finally {
      busy = false;
      buttons.forEach((b) => {
        b.disabled = false;
      });
    }
  }

  const el = h(
    "div",
    { class: "scn" },
    h(
      "div",
      { class: "scn__buttons" },
      scenarios.map((s) => {
        const b = h(
          "button",
          { class: "btn", type: "button", on: { click: () => run(s) } },
          icon("play", 14),
          h(
            "span",
            null,
            s.label,
            h("small", { class: "scn__hint", text: ` · ${s.hint}` }),
          ),
        );
        buttons.push(b);
        return b;
      }),
    ),
    status,
  );
  return { el };
}

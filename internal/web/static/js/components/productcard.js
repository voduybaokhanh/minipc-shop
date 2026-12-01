import { h } from "../dom.js";
import { money } from "../format.js";
import { addToCart } from "../store.js";
import {
  OUT_OF_STOCK_ID,
  OUT_OF_STOCK_QTY,
  LOW_STOCK_UNITS,
} from "../catalog.js";
import { qtyStepper } from "./stepper.js";
import { toast } from "./toast.js";
import { icon } from "./icons.js";

const SPEC_LABELS = [
  ["cpu", "CPU"],
  ["ram", "RAM"],
  ["storage", "SSD"],
  ["gpu", "GPU"],
  ["os", "OS"],
];

export function productCard(product) {
  const stepper = qtyStepper({ label: product.name, onChange: () => {} });
  const chips = SPEC_LABELS.filter(([k]) => product.specs?.[k]).map(
    ([k, label]) =>
      h(
        "li",
        { class: "chip" },
        h("span", { class: "chip__k", text: label }),
        String(product.specs[k]),
      ),
  );

  const add = h(
    "button",
    {
      class: "btn btn--primary",
      type: "button",
      on: {
        click: () => {
          addToCart(product.id, stepper.value);
          toast(`Added ${stepper.value} × ${product.name}`);
          stepper.set(1, { silent: true });
        },
      },
    },
    icon("cart", 16),
    h("span", { class: "sr-only", text: `Add ${product.name} to cart` }),
    h("span", { "aria-hidden": "true", text: "Add to cart" }),
  );

  const isDemo = product.id === OUT_OF_STOCK_ID;
  const hint =
    isDemo &&
    h(
      "div",
      { class: "notice notice--warn product-card__hint" },
      h("span", {
        text: `Only ${LOW_STOCK_UNITS} in stock — order ${OUT_OF_STOCK_QTY} to see the Saga fail`,
      }),
      h(
        "button",
        {
          class: "btn btn--sm",
          type: "button",
          on: { click: () => stepper.set(OUT_OF_STOCK_QTY) },
        },
        `Set to ${OUT_OF_STOCK_QTY}`,
      ),
    );

  return h(
    "li",
    { class: "product-card" },
    h("p", {
      class: "product-card__sku mono",
      text: product.sku ?? product.id,
    }),
    h("h3", { class: "product-card__name", text: product.name }),
    h(
      "ul",
      { class: "product-card__specs", "aria-label": "Specifications" },
      chips,
    ),
    hint,
    h(
      "div",
      { class: "product-card__foot" },
      h("p", { class: "product-card__price", text: money(product.priceCents) }),
      stepper.el,
      add,
    ),
  );
}

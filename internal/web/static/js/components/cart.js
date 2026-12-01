// Cart drawer: modal dialog with focus trap, Esc to close, and the checkout action.
import { h, rebuild } from "../dom.js";
import { money, uuid } from "../format.js";
import { describeError } from "../api.js";
import { placeOrder } from "../orders.js";
import { OUT_OF_STOCK_ID, LOW_STOCK_UNITS } from "../catalog.js";
import {
  on,
  getCart,
  getProduct,
  cartTotalCents,
  setQty,
  clearCart,
  guestName,
} from "../store.js";
import { navigate } from "../router.js";
import { trapFocus } from "./focustrap.js";
import { qtyStepper } from "./stepper.js";
import { toast } from "./toast.js";
import { icon } from "./icons.js";

let drawer,
  backdrop,
  listEl,
  totalEl,
  noticeEl,
  statusEl,
  placeBtn,
  nameInput,
  releaseTrap,
  opener;
let isOpen = false;
let pending = false;
// One idempotency key per checkout attempt: a retry of the same cart reuses it, so it can never double-order.
let attempt = null;

export function initCart(root) {
  backdrop = h("div", { class: "backdrop", on: { click: closeCart } });
  listEl = h("ul", { class: "cart__list" });
  noticeEl = h("div");
  totalEl = h("strong", { class: "cart__total mono" });
  statusEl = h("div", { class: "cart__status", "aria-live": "polite" });
  nameInput = h("input", {
    class: "input",
    id: "customer-name",
    type: "text",
    maxlength: 40,
    autocomplete: "nickname",
    placeholder: guestName(),
  });
  placeBtn = h(
    "button",
    {
      class: "btn btn--primary btn--block",
      type: "button",
      on: { click: submit },
    },
    "Place order",
  );

  drawer = h(
    "aside",
    {
      class: "drawer",
      role: "dialog",
      "aria-modal": "true",
      "aria-labelledby": "cart-title",
      inert: true,
    },
    h(
      "div",
      { class: "drawer__head" },
      h("h2", { id: "cart-title", text: "Your cart" }),
      h(
        "button",
        {
          class: "btn btn--ghost btn--icon",
          type: "button",
          "aria-label": "Close cart",
          on: { click: closeCart },
        },
        icon("close"),
      ),
    ),
    h("div", { class: "drawer__body" }, listEl, noticeEl),
    h(
      "div",
      { class: "drawer__foot" },
      h("div", { class: "cart__sum" }, h("span", { text: "Total" }), totalEl),
      h(
        "div",
        { class: "field" },
        h("label", {
          class: "field__label",
          for: "customer-name",
          text: "Your name (optional)",
        }),
        nameInput,
      ),
      statusEl,
      placeBtn,
    ),
  );
  root.append(backdrop, drawer);

  on("cart", () => {
    if (isOpen) render();
  });
  on("products", () => {
    if (isOpen) render();
  });
}

export function openCart(from) {
  opener = from ?? document.activeElement;
  isOpen = true;
  render();
  drawer.inert = false;
  drawer.classList.add("is-open");
  backdrop.classList.add("is-open");
  document.body.classList.add("is-locked");
  // Everything behind the dialog becomes inert so screen readers and Tab cannot leave it.
  document.getElementById("app").inert = true;
  releaseTrap = trapFocus(drawer, { onEscape: closeCart });
  (
    drawer.querySelector(".cart__list button, .cart__list input") ?? placeBtn
  ).focus();
}

export function closeCart() {
  if (!isOpen) return;
  isOpen = false;
  releaseTrap?.();
  drawer.classList.remove("is-open");
  backdrop.classList.remove("is-open");
  drawer.inert = true;
  document.getElementById("app").inert = false;
  document.body.classList.remove("is-locked");
  opener?.focus?.();
}

function render() {
  const items = getCart();
  rebuild(listEl, () => {
    if (!items.length)
      return h("li", {
        class: "cart__empty",
        text: "Your cart is empty. Add a mini PC to get started.",
      });
    return items.map(({ productId, quantity }) => {
      const p = getProduct(productId);
      const name = p?.name ?? productId;
      const stepper = qtyStepper({
        value: quantity,
        label: name,
        key: productId,
        onChange: (n) => setQty(productId, n),
      });
      return h(
        "li",
        { class: "cart__item" },
        h(
          "div",
          { class: "cart__info" },
          h("p", { class: "cart__name", text: name }),
          h("p", {
            class: "cart__unit mono",
            text: p ? `${money(p.priceCents)} each` : "Price unavailable",
          }),
        ),
        stepper.el,
        h("p", {
          class: "cart__line mono",
          text: p ? money(p.priceCents * quantity) : "—",
        }),
        h(
          "button",
          {
            class: "btn btn--ghost btn--icon",
            type: "button",
            "aria-label": `Remove ${name} from cart`,
            "data-fk": `${productId}:rm`,
            on: { click: () => setQty(productId, 0) },
          },
          icon("trash", 18),
        ),
      );
    });
  });
  totalEl.textContent = money(cartTotalCents());
  const demo = items.find(
    (i) => i.productId === OUT_OF_STOCK_ID && i.quantity > LOW_STOCK_UNITS,
  );
  noticeEl.replaceChildren(
    demo
      ? h(
          "div",
          { class: "notice notice--warn", role: "status" },
          `Saga demo: only ${LOW_STOCK_UNITS} units of ${getProduct(OUT_OF_STOCK_ID)?.name ?? OUT_OF_STOCK_ID} exist, so inventory will reject this order.`,
        )
      : "",
  );
  placeBtn.disabled = pending || !items.length;
}

function setStatus(kind, text) {
  statusEl.replaceChildren(
    text
      ? h("div", {
          class: `notice notice--${kind}`,
          role: kind === "error" ? "alert" : null,
          text,
        })
      : "",
  );
}

async function submit() {
  const items = getCart();
  if (!items.length || pending) return;
  const customerId = nameInput.value.trim() || guestName();
  const sig = JSON.stringify([customerId, items]);
  if (!attempt || attempt.sig !== sig) attempt = { sig, key: uuid() };

  pending = true;
  placeBtn.disabled = true;
  placeBtn.replaceChildren(
    h("span", { class: "spinner", "aria-hidden": "true" }),
    "Placing order...",
  );
  setStatus("info", "");
  try {
    const order = await placeOrder({
      customerId,
      items,
      idempotencyKey: attempt.key,
    });
    attempt = null;
    clearCart();
    closeCart();
    toast("Order accepted. Tracking it live.");
    navigate(`/order/${order.id}`);
  } catch (err) {
    const retryNote =
      err.code === "upstream_unavailable"
        ? " Retrying is safe: the same request key is reused, so no duplicate order is created."
        : "";
    setStatus("error", `${describeError(err)}${retryNote}`);
    placeBtn.replaceChildren("Retry order");
  } finally {
    pending = false;
    if (placeBtn.textContent.startsWith("Placing"))
      placeBtn.replaceChildren("Place order");
    placeBtn.disabled = !getCart().length;
  }
}

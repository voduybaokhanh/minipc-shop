import { h } from "../dom.js";

let region = null;

export function initToasts(parent) {
  region = h("div", { class: "toasts", role: "status", "aria-live": "polite" });
  parent.append(region);
}

// action: { label, href } renders a link inside the toast.
export function toast(message, { kind = "info", action, ms = 5000 } = {}) {
  const el = h(
    "div",
    { class: `toast${kind === "error" ? " toast--error" : ""}` },
    h("span", { class: "toast__msg", text: message }),
    action && h("a", { href: action.href, text: action.label }),
  );
  region.append(el);
  setTimeout(() => el.remove(), kind === "error" ? ms * 2 : ms);
}

import { h } from "../dom.js";
import { on, cartCount, effectiveTheme, toggleTheme } from "../store.js";
import { onRoute, currentPath } from "../router.js";
import { stream, STATE_LABEL } from "../stream.js";
import { icon } from "./icons.js";
import { openCart } from "./cart.js";

const NAV = [
  { href: "#/", path: "/", label: "Shop" },
  { href: "#/live", path: "/live", label: "Live system" },
  { href: "#/orders", path: "/orders", label: "Orders" },
];

export function initHeader(root) {
  const links = NAV.map((n) => {
    const a = h("a", { class: "nav__link", href: n.href }, n.label);
    if (n.path === "/live") {
      const dot = h("span", { class: "conn-dot", "aria-hidden": "true" });
      const sr = h("span", { class: "sr-only" });
      const paint = (s) => {
        dot.className = `conn-dot conn-dot--${s}`;
        sr.textContent = ` (${STATE_LABEL[s].toLowerCase()})`;
      };
      paint(stream.getState());
      stream.onState(paint);
      a.append(dot, sr);
    }
    return a;
  });

  const themeBtn = h("button", {
    class: "btn btn--ghost btn--icon",
    type: "button",
    on: { click: toggleTheme },
  });
  const badge = h("span", { class: "badge", "aria-hidden": "true" });
  const cartBtn = h(
    "button",
    {
      class: "btn btn--icon cart-btn",
      type: "button",
      "aria-haspopup": "dialog",
      on: { click: (e) => openCart(e.currentTarget) },
    },
    icon("cart"),
    badge,
  );

  function paintTheme() {
    const dark = effectiveTheme() === "dark";
    themeBtn.replaceChildren(icon(dark ? "sun" : "moon"));
    themeBtn.setAttribute(
      "aria-label",
      dark ? "Switch to light theme" : "Switch to dark theme",
    );
  }
  function paintCart() {
    const n = cartCount();
    badge.textContent = n;
    badge.hidden = n === 0;
    cartBtn.setAttribute(
      "aria-label",
      `Open cart, ${n} ${n === 1 ? "item" : "items"}`,
    );
  }
  function paintNav(path) {
    for (const [i, n] of NAV.entries()) {
      const active = n.path === "/" ? path === "/" : path.startsWith(n.path);
      if (active) links[i].setAttribute("aria-current", "page");
      else links[i].removeAttribute("aria-current");
    }
  }

  root.append(
    h(
      "div",
      { class: "site-header__inner" },
      h(
        "a",
        { class: "brand", href: "#/", "aria-label": "MiniPC Shop home" },
        h("span", { class: "brand__mark" }, icon("chip", 20)),
        h(
          "span",
          null,
          h("span", { class: "brand__name", text: "MiniPC Shop" }),
          h("span", { class: "brand__tag", text: "saga demo" }),
        ),
      ),
      h("nav", { class: "nav", "aria-label": "Primary" }, links),
      h("div", { class: "header-actions" }, themeBtn, cartBtn),
    ),
  );

  on("theme", paintTheme);
  on("cart", paintCart);
  onRoute(paintNav);
  matchMedia("(prefers-color-scheme: dark)").addEventListener(
    "change",
    paintTheme,
  );
  paintTheme();
  paintCart();
  paintNav(currentPath());
}

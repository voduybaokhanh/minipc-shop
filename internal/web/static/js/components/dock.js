// Collapsible live-system dock pinned to the bottom of the shop page. The panel only exists while expanded.
import { h } from "../dom.js";
import { local } from "../storage.js";
import { stream, STATE_LABEL } from "../stream.js";
import { createLivePanel } from "./livepanel.js";
import { icon } from "./icons.js";

export function createDock() {
  let open = local.get("dock", false) === true;
  let panel = null;

  const dot = h("span", { class: "conn-dot", "aria-hidden": "true" });
  const state = h("span", { class: "dock__state" });
  const chevron = h("span", { class: "dock__chevron" }, icon("chevron", 18));
  const toggle = h(
    "button",
    {
      class: "dock__toggle",
      type: "button",
      "aria-controls": "dock-body",
      on: { click: () => setOpen(!open) },
    },
    icon("pulse", 18),
    h("span", { class: "dock__title", text: "Live system" }),
    dot,
    state,
    chevron,
  );
  const body = h("div", { class: "dock__body", id: "dock-body" });
  const el = h(
    "section",
    { class: "dock", "aria-label": "Live system dock" },
    h(
      "div",
      { class: "dock__bar" },
      toggle,
      h("a", {
        class: "btn btn--sm btn--ghost",
        href: "#/live",
        text: "Open full view",
      }),
    ),
    body,
  );

  const paintState = (s) => {
    dot.className = `conn-dot conn-dot--${s}`;
    state.textContent = STATE_LABEL[s];
  };
  const unsub = stream.onState(paintState);
  paintState(stream.getState());

  function setOpen(next) {
    open = next;
    local.set("dock", open);
    toggle.setAttribute("aria-expanded", String(open));
    el.classList.toggle("is-open", open);
    body.hidden = !open;
    if (open && !panel) {
      panel = createLivePanel({ compact: true });
      body.replaceChildren(panel.el);
    } else if (!open && panel) {
      panel.destroy();
      panel = null;
      body.replaceChildren();
    }
  }
  setOpen(open);

  return {
    el,
    destroy() {
      unsub();
      panel?.destroy();
    },
  };
}

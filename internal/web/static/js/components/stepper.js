import { h } from "../dom.js";
import { icon } from "./icons.js";

// Quantity stepper. `key` makes the controls restorable by dom.rebuild().
export function qtyStepper({
  value = 1,
  min = 1,
  max = 99,
  label,
  key,
  onChange,
}) {
  let current = value;
  const input = h("input", {
    class: "qty__input",
    type: "number",
    inputmode: "numeric",
    min,
    max,
    value,
    "aria-label": `Quantity for ${label}`,
    "data-fk": key && `${key}:in`,
  });
  const dec = h(
    "button",
    {
      class: "qty__btn",
      type: "button",
      "aria-label": `Decrease quantity of ${label}`,
      "data-fk": key && `${key}:dec`,
      on: { click: () => set(current - 1) },
    },
    icon("minus", 16),
  );
  const inc = h(
    "button",
    {
      class: "qty__btn",
      type: "button",
      "aria-label": `Increase quantity of ${label}`,
      "data-fk": key && `${key}:inc`,
      on: { click: () => set(current + 1) },
    },
    icon("plus", 16),
  );
  const el = h(
    "div",
    { class: "qty", role: "group", "aria-label": `Quantity of ${label}` },
    dec,
    input,
    inc,
  );

  function set(n, { silent = false } = {}) {
    current = Math.min(max, Math.max(min, Math.round(n) || min));
    input.value = current;
    dec.disabled = current <= min;
    inc.disabled = current >= max;
    if (!silent) onChange?.(current);
  }
  input.addEventListener("change", () => set(Number(input.value)));
  set(value, { silent: true });

  return {
    el,
    set,
    get value() {
      return current;
    },
  };
}

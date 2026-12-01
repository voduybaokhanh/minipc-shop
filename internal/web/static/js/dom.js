// Tiny DOM builder. All text goes through text nodes / textContent, never innerHTML.
const PROPS = new Set(["value", "checked", "disabled", "hidden", "selected"]);
const SVG_NS = "http://www.w3.org/2000/svg";

function apply(el, props) {
  // Callers pass `null` for "no props"; a `= {}` default only covers undefined.
  for (const [k, v] of Object.entries(props ?? {})) {
    if (v == null || v === false) continue;
    if (k === "class") el.className = v;
    else if (k === "text") el.textContent = v;
    else if (k === "on")
      for (const [ev, fn] of Object.entries(v)) el.addEventListener(ev, fn);
    else if (k === "data")
      for (const [dk, dv] of Object.entries(v)) el.dataset[dk] = dv;
    else if (PROPS.has(k)) el[k] = v;
    else el.setAttribute(k, v === true ? "" : String(v));
  }
}

function append(el, kids) {
  for (const kid of kids) {
    if (kid == null || kid === false) continue;
    if (Array.isArray(kid)) append(el, kid);
    else
      el.append(
        kid instanceof Node ? kid : document.createTextNode(String(kid)),
      );
  }
}

export function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag);
  apply(el, props);
  append(el, kids);
  return el;
}

export function svg(tag, attrs = {}, ...kids) {
  const el = document.createElementNS(SVG_NS, tag);
  for (const [k, v] of Object.entries(attrs ?? {}))
    el.setAttribute(k, String(v));
  append(el, kids);
  return el;
}

// Rebuilds `container` while keeping keyboard focus on the element carrying the same data-fk.
export function rebuild(container, build) {
  const active = document.activeElement;
  const key = active && container.contains(active) ? active.dataset.fk : null;
  // replaceChildren turns `false`/`null` into the text "false"/"null": drop them like h() does.
  container.replaceChildren(
    ...[].concat(build()).filter((kid) => kid != null && kid !== false),
  );
  if (key) container.querySelector(`[data-fk="${CSS.escape(key)}"]`)?.focus();
}

export function rafBatch(fn) {
  let queued = false;
  return () => {
    if (queued) return;
    queued = true;
    requestAnimationFrame(() => {
      queued = false;
      fn();
    });
  };
}

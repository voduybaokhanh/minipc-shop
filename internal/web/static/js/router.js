// Hash router. A view is { mount(container, params) -> { destroy?, title? } }.
import { h } from "./dom.js";
import { errorState } from "./components/states.js";

const routes = [];
const listeners = new Set();
let container = null;
let current = null;

export function route(pattern, view) {
  const keys = [];
  const re = new RegExp(
    `^${pattern.replace(/:(\w+)/g, (_, k) => (keys.push(k), "([^/]+)"))}$`,
  );
  routes.push({ re, keys, view });
}

export const currentPath = () => location.hash.slice(1) || "/";
export const navigate = (path) => {
  location.hash = `#${path}`;
};
export function onRoute(fn) {
  listeners.add(fn);
  return () => listeners.delete(fn);
}

function render() {
  current?.destroy?.();
  current = null;
  container.replaceChildren();
  const path = currentPath();
  let title = "Not found";
  for (const { re, keys, view } of routes) {
    const m = re.exec(path);
    if (!m) continue;
    const params = Object.fromEntries(
      keys.map((k, i) => [k, decodeURIComponent(m[i + 1])]),
    );
    try {
      current = view.mount(container, params) ?? {};
      title = current.title ?? "MiniPC Shop";
    } catch (err) {
      title = "Error";
      container.replaceChildren(
        h(
          "div",
          { class: "container page" },
          errorState({
            title: "This page failed to load",
            message: err.message,
            onRetry: render,
          }),
        ),
      );
    }
    break;
  }
  if (title === "Not found") {
    container.replaceChildren(
      h(
        "div",
        { class: "container page" },
        errorState({
          title: "Page not found",
          message: `Nothing lives at ${path}.`,
          actionLabel: "Back to the shop",
          onRetry: () => navigate("/"),
        }),
      ),
    );
  }
  document.title = title === "MiniPC Shop" ? title : `${title} · MiniPC Shop`;
  window.scrollTo(0, 0);
  container.querySelector("h1")?.setAttribute("tabindex", "-1");
  container.querySelector("h1")?.focus({ preventScroll: true });
  for (const fn of listeners) fn(path);
}

export function startRouter(el) {
  container = el;
  window.addEventListener("hashchange", render);
  render();
}

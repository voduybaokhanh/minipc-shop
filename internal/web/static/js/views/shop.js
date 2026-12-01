import { h } from "../dom.js";
import { loadProducts } from "../catalog.js";
import { describeError } from "../api.js";
import { money } from "../format.js";
import { productCard } from "../components/productcard.js";
import { createDock } from "../components/dock.js";
import { emptyState, errorState, skeletonCards } from "../components/states.js";

const collator = new Intl.Collator("en", { numeric: true });

const uniqueSpec = (products, key) =>
  [...new Set(products.map((p) => p.specs?.[key]).filter(Boolean))].sort(
    collator.compare,
  );

function select(id, label, options, allLabel) {
  const el = h(
    "select",
    { class: "select", id },
    h("option", { value: "", text: allLabel }),
    options.map((o) => h("option", { value: o, text: o })),
  );
  return {
    el,
    field: h(
      "div",
      { class: "field" },
      h("label", { class: "field__label", for: id, text: label }),
      el,
    ),
  };
}

export const shopView = {
  mount(container) {
    let products = [];
    const filters = {
      q: "",
      ram: "",
      storage: "",
      os: "",
      min: "",
      max: "",
      sort: "",
    };

    const grid = h(
      "ul",
      { class: "grid", "aria-label": "Products" },
      skeletonCards(8),
    );
    const count = h("p", { class: "toolbar__count", "aria-live": "polite" });
    const search = h("input", {
      class: "input",
      id: "f-q",
      type: "search",
      placeholder: "Search name, CPU, GPU...",
      autocomplete: "off",
    });
    const ram = select("f-ram", "RAM", [], "Any RAM");
    const storage = select("f-storage", "Storage", [], "Any storage");
    const os = select("f-os", "OS", [], "Any OS");
    const min = h("input", {
      class: "input",
      id: "f-min",
      type: "number",
      min: 0,
      inputmode: "numeric",
      placeholder: "Min $",
    });
    const max = h("input", {
      class: "input",
      id: "f-max",
      type: "number",
      min: 0,
      inputmode: "numeric",
      placeholder: "Max $",
    });
    const sort = h(
      "select",
      { class: "select", id: "f-sort" },
      h("option", { value: "", text: "Featured" }),
      h("option", { value: "asc", text: "Price: low to high" }),
      h("option", { value: "desc", text: "Price: high to low" }),
    );
    const reset = h("button", {
      class: "btn btn--ghost",
      type: "button",
      text: "Reset filters",
      on: { click: resetFilters },
    });

    const toolbar = h(
      "form",
      {
        class: "toolbar",
        role: "search",
        "aria-label": "Filter products",
        on: { submit: (e) => e.preventDefault() },
      },
      h(
        "div",
        { class: "field toolbar__search" },
        h("label", { class: "field__label", for: "f-q", text: "Search" }),
        search,
      ),
      ram.field,
      storage.field,
      os.field,
      h(
        "div",
        { class: "field" },
        h("label", {
          class: "field__label",
          for: "f-min",
          text: "Min price (USD)",
        }),
        min,
      ),
      h(
        "div",
        { class: "field" },
        h("label", {
          class: "field__label",
          for: "f-max",
          text: "Max price (USD)",
        }),
        max,
      ),
      h(
        "div",
        { class: "field" },
        h("label", { class: "field__label", for: "f-sort", text: "Sort" }),
        sort,
      ),
      reset,
    );
    toolbar.hidden = true;

    function sync() {
      filters.q = search.value.trim().toLowerCase();
      filters.ram = ram.el.value;
      filters.storage = storage.el.value;
      filters.os = os.el.value;
      filters.min = min.value;
      filters.max = max.value;
      filters.sort = sort.value;
      renderGrid();
    }
    toolbar.addEventListener("input", sync);
    toolbar.addEventListener("change", sync);

    function resetFilters() {
      toolbar.reset();
      sync();
      search.focus();
    }

    function visible() {
      const lo = filters.min === "" ? -Infinity : Number(filters.min) * 100;
      const hi = filters.max === "" ? Infinity : Number(filters.max) * 100;
      const list = products.filter((p) => {
        const s = p.specs ?? {};
        if (filters.ram && s.ram !== filters.ram) return false;
        if (filters.storage && s.storage !== filters.storage) return false;
        if (filters.os && s.os !== filters.os) return false;
        if (p.priceCents < lo || p.priceCents > hi) return false;
        if (filters.q) {
          const hay = [p.name, p.sku, p.id, ...Object.values(s)]
            .join(" ")
            .toLowerCase();
          if (!hay.includes(filters.q)) return false;
        }
        return true;
      });
      if (filters.sort === "asc")
        list.sort((a, b) => a.priceCents - b.priceCents);
      if (filters.sort === "desc")
        list.sort((a, b) => b.priceCents - a.priceCents);
      return list;
    }

    function renderGrid() {
      const list = visible();
      count.textContent = `${list.length} of ${products.length} products`;
      if (!list.length) {
        grid.replaceChildren(
          h(
            "li",
            { class: "grid__full" },
            emptyState({
              title: "No mini PCs match",
              message: "Try widening the price range or clearing a filter.",
              actionLabel: "Reset filters",
              onAction: resetFilters,
            }),
          ),
        );
        return;
      }
      grid.replaceChildren(...list.map(productCard));
    }

    function fillOptions() {
      const fill = (sel, values, all) =>
        sel.el.replaceChildren(
          h("option", { value: "", text: all }),
          ...values.map((v) => h("option", { value: v, text: v })),
        );
      fill(ram, uniqueSpec(products, "ram"), "Any RAM");
      fill(storage, uniqueSpec(products, "storage"), "Any storage");
      fill(os, uniqueSpec(products, "os"), "Any OS");
      const prices = products.map((p) => p.priceCents);
      if (prices.length) {
        min.placeholder = `Min (from ${money(Math.min(...prices))})`;
        max.placeholder = `Max (to ${money(Math.max(...prices))})`;
      }
    }

    async function load(force = false) {
      toolbar.hidden = true;
      count.textContent = "";
      grid.replaceChildren(...skeletonCards(8));
      try {
        products = await loadProducts({ force });
      } catch (err) {
        grid.replaceChildren(
          h(
            "li",
            { class: "grid__full" },
            errorState({
              title: "Could not load products",
              message: describeError(err),
              onRetry: () => load(true),
            }),
          ),
        );
        return;
      }
      if (!products.length) {
        grid.replaceChildren(
          h(
            "li",
            { class: "grid__full" },
            emptyState({
              title: "The catalog is empty",
              message: "The product service returned no products.",
              actionLabel: "Reload",
              onAction: () => load(true),
            }),
          ),
        );
        return;
      }
      fillOptions();
      toolbar.hidden = false;
      sync();
    }

    const dock = createDock();
    document.body.classList.add("has-dock");

    container.append(
      h(
        "div",
        { class: "container page" },
        h(
          "section",
          { class: "hero" },
          h("p", { class: "eyebrow", text: "Distributed systems demo" }),
          h("h1", { text: "Mini PCs, ordered by a saga." }),
          h("p", {
            class: "page__lede",
            text: "Place an order and watch it hop across separate order, inventory, payment and notification services in real time, including the failure paths.",
          }),
          h(
            "div",
            { class: "hero__actions" },
            h("a", {
              class: "btn btn--primary",
              href: "#/live",
              text: "Open the live system",
            }),
            h("a", { class: "btn", href: "#/orders", text: "My orders" }),
          ),
        ),
        h(
          "section",
          { "aria-labelledby": "catalog-title" },
          h("h2", { id: "catalog-title", class: "sr-only", text: "Catalog" }),
          toolbar,
          count,
          grid,
        ),
      ),
      dock.el,
    );

    load();
    return {
      title: "Shop",
      destroy() {
        dock.destroy();
        document.body.classList.remove("has-dock");
      },
    };
  },
};

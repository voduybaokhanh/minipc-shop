// App state with topic-based change notifications. Cart, orders, theme and guest id persist in localStorage.
import { local } from "./storage.js";
import { randomChars } from "./format.js";

const MAX_QTY = 99;
const MAX_ORDERS = 20;

function loadCart() {
  const raw = local.get("cart", {});
  const cart = {};
  if (raw && typeof raw === "object") {
    for (const [id, qty] of Object.entries(raw)) {
      if (Number.isInteger(qty) && qty > 0) cart[id] = Math.min(qty, MAX_QTY);
    }
  }
  return cart;
}

const state = {
  products: [],
  cart: loadCart(),
  orders: Array.isArray(local.get("orders", [])) ? local.get("orders", []) : [],
  config: { jaegerUrl: "" },
  theme: local.get("theme", null),
};

const subs = new Map();

export function on(topic, fn) {
  if (!subs.has(topic)) subs.set(topic, new Set());
  subs.get(topic).add(fn);
  return () => subs.get(topic).delete(fn);
}

function emit(topic) {
  for (const fn of subs.get(topic) ?? []) fn();
}

// Products
export function setProducts(list) {
  state.products = list;
  emit("products");
}
export const getProducts = () => state.products;
export const getProduct = (id) => state.products.find((p) => p.id === id);

// Cart
export const getCart = () =>
  Object.entries(state.cart).map(([productId, quantity]) => ({
    productId,
    quantity,
  }));
export const cartCount = () =>
  Object.values(state.cart).reduce((a, b) => a + b, 0);
export const cartTotalCents = () =>
  getCart().reduce(
    (sum, { productId, quantity }) =>
      sum + (getProduct(productId)?.priceCents ?? 0) * quantity,
    0,
  );

function saveCart() {
  local.set("cart", state.cart);
  emit("cart");
}
export function addToCart(productId, quantity = 1) {
  state.cart[productId] = Math.min(
    MAX_QTY,
    (state.cart[productId] ?? 0) + quantity,
  );
  saveCart();
}
export function setQty(productId, quantity) {
  if (quantity <= 0) delete state.cart[productId];
  else state.cart[productId] = Math.min(MAX_QTY, quantity);
  saveCart();
}
export function clearCart() {
  state.cart = {};
  saveCart();
}

// Orders (recent list)
export const getOrders = () => state.orders;
function saveOrders() {
  local.set("orders", state.orders);
  emit("orders");
}
export function rememberOrder(order) {
  state.orders = [
    order,
    ...state.orders.filter((o) => o.id !== order.id),
  ].slice(0, MAX_ORDERS);
  saveOrders();
}
export function updateOrder(id, patch) {
  const found = state.orders.find((o) => o.id === id);
  if (!found || Object.entries(patch).every(([k, v]) => found[k] === v)) return;
  Object.assign(found, patch);
  saveOrders();
}
export function clearOrders() {
  state.orders = [];
  saveOrders();
}

// Config
export const getConfig = () => state.config;
export function setConfig(cfg) {
  state.config = { jaegerUrl: "", ...cfg };
  emit("config");
}

// Theme: null follows the OS.
export function effectiveTheme() {
  return (
    state.theme ??
    (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light")
  );
}
export function toggleTheme() {
  state.theme = effectiveTheme() === "dark" ? "light" : "dark";
  local.set("theme", state.theme);
  document.documentElement.dataset.theme = state.theme;
  emit("theme");
}

export function guestName() {
  let id = local.get("guest", null);
  if (typeof id !== "string") {
    id = `guest-${randomChars(4)}`;
    local.set("guest", id);
  }
  return id;
}

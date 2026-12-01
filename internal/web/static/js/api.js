// Single gateway client: every network call in the app goes through here.
import { session } from "./storage.js";

export class ApiError extends Error {
  constructor(status, code, message) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

let tokenInfo = session.get("token", null);
let tokenInflight = null;

function isFresh(info) {
  if (!info || !info.token) return false;
  const raw = info.expiresAt;
  const exp =
    typeof raw === "number" ? raw * (raw < 1e12 ? 1000 : 1) : Date.parse(raw);
  return !Number.isFinite(exp) || exp - Date.now() > 5000;
}

async function send(path, { method = "GET", body, token, signal } = {}) {
  const headers = { Accept: "application/json" };
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (token) headers.Authorization = `Bearer ${token}`;
  let res;
  try {
    res = await fetch(path, {
      method,
      headers,
      signal,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  } catch (err) {
    if (err.name === "AbortError") throw err;
    throw new ApiError(0, "network", "Cannot reach the server.");
  }
  let json = null;
  try {
    json = await res.json();
  } catch {
    // Non-JSON body: fall through to the status handling below.
  }
  if (!res.ok) {
    throw new ApiError(
      res.status,
      json?.error?.code ?? `http_${res.status}`,
      json?.error?.message ?? res.statusText ?? "Request failed",
    );
  }
  return json && "data" in json ? json.data : json;
}

export function ensureToken(force = false) {
  if (!force && isFresh(tokenInfo)) return Promise.resolve(tokenInfo.token);
  if (!tokenInflight) {
    tokenInflight = send("/auth/demo-token", { method: "POST" })
      .then((info) => {
        tokenInfo = info;
        session.set("token", info);
        return info.token;
      })
      .finally(() => {
        tokenInflight = null;
      });
  }
  return tokenInflight;
}

async function request(path, opts = {}) {
  if (!opts.auth) return send(path, opts);
  try {
    return await send(path, { ...opts, token: await ensureToken() });
  } catch (err) {
    if (err.status !== 401) throw err;
    return send(path, { ...opts, token: await ensureToken(true) });
  }
}

export const getProducts = ({ limit = 50, offset = 0 } = {}) =>
  request(`/products?limit=${limit}&offset=${offset}`);
export const getConfig = () => request("/config");
export const createOrder = (payload) =>
  request("/orders", { method: "POST", body: payload, auth: true });
export const getOrder = (id) =>
  request(`/orders/${encodeURIComponent(id)}`, { auth: true });
export const getOrderEvents = (orderId) =>
  request(`/events?orderId=${encodeURIComponent(orderId)}`);
export const chat = (message, history) =>
  request("/ai/chat", {
    method: "POST",
    body: { message, history },
    auth: true,
  });

// One place that turns any failure into text a visitor can act on.
export function describeError(err) {
  if (!(err instanceof ApiError))
    return err?.message || "Something went wrong.";
  switch (err.code) {
    case "network":
      return "Cannot reach the server. Check your connection and try again.";
    case "invalid_input":
      return `The request was rejected: ${err.message}`;
    case "upstream_unavailable":
      return "A backend service is temporarily unavailable. Please try again in a moment.";
    case "llm_not_configured":
      return "The AI advisor is offline (no API key configured on this deployment).";
    default:
      if (err.status === 401)
        return "Your demo session expired and could not be renewed. Reload the page.";
      if (err.status === 429)
        return "Too many requests. Wait a few seconds and try again.";
      return err.message || `Request failed (${err.status}).`;
  }
}

// Single home for formatting and small value helpers.
const usd = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
});

export const money = (cents) =>
  Number.isFinite(cents) ? usd.format(cents / 100) : "—";

export function formatMs(ms) {
  if (!Number.isFinite(ms)) return "";
  if (ms < 1000) return `${Math.round(ms)} ms`;
  return `${(ms / 1000).toFixed(2)} s`;
}

export function clockTime(ms) {
  const d = new Date(ms);
  const p = (n, w = 2) => String(n).padStart(w, "0");
  return `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}.${p(d.getMilliseconds(), 3)}`;
}

export function dateTime(ms) {
  return new Date(ms).toLocaleString([], {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

export const shortId = (id) => String(id ?? "").slice(0, 8);

export const plural = (n, one, many = `${one}s`) =>
  `${n} ${n === 1 ? one : many}`;

// Event timestamp in ms; falls back to arrival time when the server value is unparseable.
export function eventTime(e) {
  const t = Date.parse(e.at);
  return Number.isFinite(t) ? t : (e.rx ?? Date.now());
}

export function detailText(detail) {
  if (detail == null || detail === "") return "";
  if (typeof detail === "string") return detail;
  if (typeof detail === "object") {
    const msg = detail.reason ?? detail.message ?? detail.error;
    if (msg) return String(msg);
    const json = JSON.stringify(detail);
    return json.length > 140 ? `${json.slice(0, 137)}...` : json;
  }
  return String(detail);
}

const ALPHABET = "abcdefghijklmnopqrstuvwxyz0123456789";

export function randomChars(n) {
  const buf = new Uint8Array(n);
  crypto.getRandomValues(buf);
  return Array.from(buf, (b) => ALPHABET[b % ALPHABET.length]).join("");
}

// crypto.randomUUID only exists in secure contexts; the demo may be served over plain http on a LAN.
export function uuid() {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  const b = crypto.getRandomValues(new Uint8Array(16));
  b[6] = (b[6] & 0x0f) | 0x40;
  b[8] = (b[8] & 0x3f) | 0x80;
  const hex = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

export function pickRandom(list) {
  return list[Math.floor(Math.random() * list.length)];
}

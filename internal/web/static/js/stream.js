// Single shared EventSource for /events/stream. Dedupes by event id (the server replays history on reconnect).
import { EVENT_TYPES } from "./eventmeta.js";

const MAX_HISTORY = 500;
const RECONNECT_MS = 3000;

let source = null;
let state = "connecting";
let retryTimer = null;
const history = [];
const seen = new Set();
const eventSubs = new Set();
const stateSubs = new Set();

function setState(next) {
  if (state === next) return;
  state = next;
  for (const fn of stateSubs) fn(state);
}

function ingest(raw) {
  let e;
  try {
    e = JSON.parse(raw);
  } catch {
    return; // a malformed frame must not kill the stream
  }
  if (e && !e.type && e.data) e = e.data;
  if (!e || !e.type) return;
  e.id = e.id ?? `${e.type}:${e.orderId}:${e.at}`;
  if (seen.has(e.id)) return;
  if (seen.size > 5000) seen.clear();
  seen.add(e.id);
  e.rx = Date.now();
  history.push(e);
  if (history.length > MAX_HISTORY) history.shift();
  for (const fn of eventSubs) fn(e);
}

function connect() {
  clearTimeout(retryTimer);
  source = new EventSource("/events/stream");
  source.onopen = () => setState("connected");
  source.onmessage = (m) => ingest(m.data);
  for (const type of EVENT_TYPES)
    source.addEventListener(type, (m) => ingest(m.data));
  source.onerror = () => {
    setState("reconnecting");
    // Browsers retry on their own unless the connection was closed for good.
    if (source.readyState === EventSource.CLOSED) {
      source.close();
      retryTimer = setTimeout(connect, RECONNECT_MS);
    }
  };
}

export const stream = {
  start() {
    if (!source) connect();
  },
  getState: () => state,
  getHistory: () => history.slice(),
  forOrder: (orderId) => history.filter((e) => e.orderId === orderId),
  onEvent(fn) {
    eventSubs.add(fn);
    return () => eventSubs.delete(fn);
  },
  onState(fn) {
    stateSubs.add(fn);
    return () => stateSubs.delete(fn);
  },
};

export const STATE_LABEL = {
  connecting: "Connecting",
  connected: "Connected",
  reconnecting: "Reconnecting",
};

// Lane + tone for each saga event type. Shared by swimlane, log and tracker.
export const LANES = ["order", "inventory", "payment", "notification"];

export const EVENT_META = {
  OrderCreated: { lane: 0, tone: "info", glyph: "+", label: "Order created" },
  StockReserved: { lane: 1, tone: "ok", glyph: "✓", label: "Stock reserved" },
  StockRejected: { lane: 1, tone: "fail", glyph: "✕", label: "Stock rejected" },
  PaymentSucceeded: {
    lane: 2,
    tone: "ok",
    glyph: "✓",
    label: "Payment succeeded",
  },
  PaymentFailed: { lane: 2, tone: "fail", glyph: "✕", label: "Payment failed" },
  OrderConfirmed: { lane: 0, tone: "ok", glyph: "✓", label: "Order confirmed" },
  OrderFailed: { lane: 0, tone: "fail", glyph: "✕", label: "Order failed" },
};

export const EVENT_TYPES = Object.keys(EVENT_META);

export const metaFor = (type) =>
  EVENT_META[type] ?? { lane: 0, tone: "info", glyph: "•", label: type };

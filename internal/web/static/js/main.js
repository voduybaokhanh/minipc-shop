import { ensureToken, getConfig, describeError } from "./api.js";
import { setConfig, updateOrder } from "./store.js";
import { stream } from "./stream.js";
import { route, startRouter } from "./router.js";
import { initHeader } from "./components/header.js";
import { initCart } from "./components/cart.js";
import { initAdvisor } from "./components/advisor.js";
import { initToasts, toast } from "./components/toast.js";
import { loadProducts } from "./catalog.js";
import { shopView } from "./views/shop.js";
import { liveView } from "./views/live.js";
import { ordersView, orderDetailView } from "./views/orders.js";

const overlays = document.getElementById("overlays");

initToasts(overlays);
initCart(overlays);
initAdvisor(overlays);
initHeader(document.getElementById("site-header"));

route("/", shopView);
route("/live", liveView);
route("/orders", ordersView);
route("/order/:id", orderDetailView);

// Keep the recent-orders list current from anywhere in the app.
stream.onEvent((e) => {
  if (e.type === "OrderConfirmed")
    updateOrder(e.orderId, { status: "confirmed" });
  if (e.type === "OrderFailed") updateOrder(e.orderId, { status: "failed" });
});
stream.start();

startRouter(document.getElementById("main"));

// Background warm-ups. Failures are surfaced where the data is needed (shop grid, checkout), plus one toast here.
ensureToken().catch((err) =>
  toast(`Demo session unavailable: ${describeError(err)}`, { kind: "error" }),
);
getConfig()
  .then(setConfig)
  .catch(() => setConfig({ jaegerUrl: "" })); // no trace links without config; not user-facing
loadProducts().catch(() => {});

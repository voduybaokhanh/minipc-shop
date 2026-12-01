// Checkout service: creates the order and records it in the recent-orders list.
import { createOrder } from './api.js';
import { rememberOrder } from './store.js';

export async function placeOrder({ customerId, items, idempotencyKey }) {
  const order = await createOrder({ customerId, items, idempotencyKey });
  rememberOrder({
    id: order.id,
    totalCents: order.totalCents,
    status: order.status ?? 'pending',
    createdAt: Date.now(),
    items,
  });
  return order;
}

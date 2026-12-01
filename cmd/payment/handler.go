package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minipc-shop/internal/payment"
	"minipc-shop/internal/platform/mq"
)

// chargeOutcome maps a ChargeTx result to the event to emit. A decline is a business outcome
// (PaymentFailed); any other error is returned for retry (retry != nil, no event).
func chargeOutcome(orderID string, res payment.Result, err error) (eventType string, data any, retry error) {
	switch {
	case err == nil:
		return mq.TypePaymentSucceeded, mq.PaymentSucceeded{OrderID: orderID, PaymentID: res.PaymentID}, nil
	case errors.Is(err, payment.ErrDeclined):
		return mq.TypePaymentFailed, mq.PaymentFailed{OrderID: orderID, Reason: err.Error()}, nil
	default:
		return "", nil, err
	}
}

// handle charges inside the inbox tx. The simulated gateway latency (PAYMENT_LATENCY_MS) therefore
// elapses with that tx open: it pins one pooled connection per in-flight message (Qos 20 bounds
// it) and holds only the uncommitted processed_events row, so no business row locks are held.
// Idempotency key = orderID, so a redelivery after a crash returns the stored charge.
func handle(pay *payment.Module) mq.Handler {
	return func(ctx context.Context, tx pgx.Tx, ev mq.Event) error {
		if ev.Type != mq.TypeStockReserved {
			return fmt.Errorf("payment: unexpected event type %q", ev.Type)
		}
		var e mq.StockReserved
		if err := json.Unmarshal(ev.Data, &e); err != nil {
			return fmt.Errorf("decode %s: %w", ev.Type, err)
		}
		res, err := pay.ChargeTx(ctx, tx, e.OrderID, e.TotalCents, e.OrderID)
		typ, data, retry := chargeOutcome(e.OrderID, res, err)
		if retry != nil {
			return retry
		}
		return mq.AddOutbox(ctx, tx, typ, data)
	}
}

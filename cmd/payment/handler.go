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
	case errors.Is(err, payment.ErrCancelled):
		return "", nil, nil // order already failed: nothing to announce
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
		switch ev.Type {
		case mq.TypeStockReserved:
			return handleCharge(ctx, tx, pay, ev)
		case mq.TypeOrderFailed:
			return handleRefund(ctx, tx, pay, ev)
		default:
			return fmt.Errorf("payment: unexpected event type %q", ev.Type)
		}
	}
}

func handleCharge(ctx context.Context, tx pgx.Tx, pay *payment.Module, ev mq.Event) error {
	var e mq.StockReserved
	if err := json.Unmarshal(ev.Data, &e); err != nil {
		return fmt.Errorf("decode %s: %w", ev.Type, err)
	}
	res, err := pay.ChargeTx(ctx, tx, e.OrderID, e.TotalCents, e.OrderID)
	typ, data, retry := chargeOutcome(e.OrderID, res, err)
	if retry != nil {
		return retry
	}
	if typ == "" {
		return nil
	}
	return mq.AddOutbox(ctx, tx, typ, data)
}

// handleRefund refunds the order's charge if one exists, and always leaves a tombstone so a charge
// still in flight is refused. PaymentRefunded is emitted only when money was actually returned.
func handleRefund(ctx context.Context, tx pgx.Tx, pay *payment.Module, ev mq.Event) error {
	var e mq.OrderFailed
	if err := json.Unmarshal(ev.Data, &e); err != nil {
		return fmt.Errorf("decode %s: %w", ev.Type, err)
	}
	paymentID, refunded, err := pay.RefundTx(ctx, tx, e.OrderID)
	if err != nil || !refunded {
		return err
	}
	return mq.AddOutbox(ctx, tx, mq.TypePaymentRefunded, mq.PaymentRefunded{OrderID: e.OrderID, PaymentID: paymentID, Reason: e.Reason})
}

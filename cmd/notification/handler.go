package main

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minipc-shop/internal/notification"
	"minipc-shop/internal/platform/mq"
)

// orderIDAndKind extracts the target order and message kind from a terminal order event.
func orderIDAndKind(ev mq.Event) (orderID, kind string, err error) {
	switch ev.Type {
	case mq.TypeOrderConfirmed:
		var e mq.OrderConfirmed
		if err := json.Unmarshal(ev.Data, &e); err != nil {
			return "", "", fmt.Errorf("decode %s: %w", ev.Type, err)
		}
		return e.OrderID, "order_confirmed", nil
	case mq.TypeOrderFailed:
		var e mq.OrderFailed
		if err := json.Unmarshal(ev.Data, &e); err != nil {
			return "", "", fmt.Errorf("decode %s: %w", ev.Type, err)
		}
		return e.OrderID, "order_failed", nil
	default:
		return "", "", fmt.Errorf("notification: unexpected event type %q", ev.Type)
	}
}

func handle(n *notification.Module) mq.Handler {
	return func(ctx context.Context, tx pgx.Tx, ev mq.Event) error {
		orderID, kind, err := orderIDAndKind(ev)
		if err != nil {
			return err
		}
		return n.NotifyTx(ctx, tx, orderID, kind)
	}
}

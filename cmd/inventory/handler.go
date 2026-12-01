package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"minipc-shop/internal/inventory"
	"minipc-shop/internal/platform/mq"
)

// reserveDecision maps a ReserveTx error to a saga outcome. Business failures become a
// StockRejected event (not a handler error, which would only retry a hopeless message);
// anything else is infrastructure and is returned for retry.
func reserveDecision(err error) (rejected bool, reason string, retry error) {
	switch {
	case err == nil:
		return false, "", nil
	case errors.Is(err, inventory.ErrInsufficientStock),
		errors.Is(err, inventory.ErrInvalidItems),
		errors.Is(err, inventory.ErrUnknownProduct):
		return true, err.Error(), nil
	default:
		return false, "", err
	}
}

func handle(inv *inventory.Module) mq.Handler {
	return func(ctx context.Context, tx pgx.Tx, ev mq.Event) error {
		switch ev.Type {
		case mq.TypeOrderCreated:
			return onOrderCreated(ctx, tx, inv, ev)
		case mq.TypePaymentFailed, mq.TypeOrderFailed:
			// Both carry orderId. PaymentFailed and the OrderFailed that follows it (or a timeout
			// OrderFailed) all land here; ReleaseTx deletes the reservation rows with RETURNING, so
			// only the first call restocks and later ones (or orders never reserved) are no-ops.
			var e struct {
				OrderID string `json:"orderId"`
			}
			if err := json.Unmarshal(ev.Data, &e); err != nil {
				return fmt.Errorf("decode %s: %w", ev.Type, err)
			}
			return inv.ReleaseTx(ctx, tx, e.OrderID) // compensation; idempotent
		default:
			return fmt.Errorf("inventory: unexpected event type %q", ev.Type)
		}
	}
}

func onOrderCreated(ctx context.Context, tx pgx.Tx, inv *inventory.Module, ev mq.Event) error {
	var e mq.OrderCreated
	if err := json.Unmarshal(ev.Data, &e); err != nil {
		return fmt.Errorf("decode %s: %w", ev.Type, err)
	}
	items := make([]inventory.Item, len(e.Items))
	for i, it := range e.Items {
		items[i] = inventory.Item{ProductID: it.ProductID, Quantity: it.Quantity}
	}
	// Savepoint: a rejected reservation may leave partial writes; roll those back but keep the
	// outer tx (inbox row + StockRejected outbox row) alive.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return fmt.Errorf("reserve savepoint: %w", err)
	}
	rerr := inv.ReserveTx(ctx, sp, e.OrderID, items)
	rejected, reason, retry := reserveDecision(rerr)
	if retry != nil {
		_ = sp.Rollback(ctx)
		return retry
	}
	if rejected {
		if err := sp.Rollback(ctx); err != nil {
			return fmt.Errorf("reserve savepoint rollback: %w", err)
		}
		return mq.AddOutbox(ctx, tx, mq.TypeStockRejected, mq.StockRejected{OrderID: e.OrderID, Reason: reason})
	}
	if err := sp.Commit(ctx); err != nil {
		return fmt.Errorf("reserve savepoint release: %w", err)
	}
	return mq.AddOutbox(ctx, tx, mq.TypeStockReserved, mq.StockReserved{OrderID: e.OrderID, TotalCents: e.TotalCents})
}

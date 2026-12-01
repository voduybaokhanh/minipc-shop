package ordersvc

import (
	"encoding/json"
	"fmt"

	"minipc-shop/internal/platform/mq"
)

const (
	StatusPending   = "pending"
	StatusConfirmed = "confirmed"
	StatusFailed    = "failed"
)

type transition struct {
	orderID string
	status  string // target status
	reason  string // fail reason, empty when confirmed
}

// decide maps a saga event to the order's target status. Pure so it is unit-testable;
// the SQL guard (status='pending') makes late/duplicate events no-ops.
func decide(ev mq.Event) (transition, error) {
	switch ev.Type {
	case mq.TypePaymentSucceeded:
		var d mq.PaymentSucceeded
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return transition{}, fmt.Errorf("decode %s: %w", ev.Type, err)
		}
		return transition{orderID: d.OrderID, status: StatusConfirmed}, nil
	case mq.TypePaymentFailed:
		var d mq.PaymentFailed
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return transition{}, fmt.Errorf("decode %s: %w", ev.Type, err)
		}
		return transition{orderID: d.OrderID, status: StatusFailed, reason: d.Reason}, nil
	case mq.TypeStockRejected:
		var d mq.StockRejected
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return transition{}, fmt.Errorf("decode %s: %w", ev.Type, err)
		}
		return transition{orderID: d.OrderID, status: StatusFailed, reason: d.Reason}, nil
	}
	return transition{}, fmt.Errorf("unexpected event type %q", ev.Type)
}

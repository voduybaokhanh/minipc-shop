// Package payment is a simulated gateway. Owns schema "payment".
package payment

import (
	"context"
	"errors"
)

var ErrDeclined = errors.New("payment: declined")

// ErrCancelled: the order was already failed (OrderFailed seen), so no money is taken.
var ErrCancelled = errors.New("payment: order cancelled")

type Result struct {
	PaymentID string `json:"paymentId"`
	Status    string `json:"status"` // "succeeded"
}

type Service interface {
	// Charge is idempotent on idempotencyKey: same key returns the stored result, never double-charges.
	// Latency and failure rate are constructor args; failures return ErrDeclined.
	Charge(ctx context.Context, orderID string, amountCents int64, idempotencyKey string) (Result, error)
}

// Constructor contract:
//   func New(pool *pgxpool.Pool, failRate float64, latencyMS int) *Module  // implements Service
//   exported `Migrations fs.FS`. No HTTP routes (internal only).

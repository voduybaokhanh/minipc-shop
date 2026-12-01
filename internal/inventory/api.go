// Package inventory owns schema "inventory". Other modules may only use the Service interface.
package inventory

import (
	"context"
	"errors"
)

var ErrInsufficientStock = errors.New("inventory: insufficient stock")

type Item struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type Service interface {
	// Reserve atomically decrements stock for all items or none (ErrInsufficientStock).
	// Idempotent per orderID: a repeat call for an already-reserved order is a no-op success.
	Reserve(ctx context.Context, orderID string, items []Item) error
	// Release returns reserved stock for orderID. Idempotent; unknown orderID is a no-op.
	Release(ctx context.Context, orderID string) error
	Available(ctx context.Context, productID string) (int, error)
}

// Constructor contract:
//   func New(pool *pgxpool.Pool) *Module           // *Module implements Service
//   func (m *Module) Register(mux *http.ServeMux)  // GET /inventory/{productId}
//   exported `Migrations fs.FS`. Migration must seed stock for every seeded catalog product
//   (inventory cannot read catalog schema: seed by the same deterministic product IDs/SKUs
//   documented in docs/seed.md).

// Package order owns schema "order" and orchestrates the order flow through the other modules'
// Service interfaces. This sequence becomes the Saga in Phase 2, so keep it explicit.
package order

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNotFound      = errors.New("order: not found")
	ErrInvalidInput  = errors.New("order: invalid input")
	ErrOutOfStock    = errors.New("order: out of stock")
	ErrPaymentFailed = errors.New("order: payment failed")
)

type LineInput struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type CreateInput struct {
	CustomerID     string      `json:"customerId"`
	Items          []LineInput `json:"items"`
	IdempotencyKey string      `json:"idempotencyKey"` // same key -> same order returned, no re-run
}

type Order struct {
	ID         string      `json:"id"`
	CustomerID string      `json:"customerId"`
	Status     string      `json:"status"` // confirmed | failed
	TotalCents int64       `json:"totalCents"`
	Items      []LineInput `json:"items"`
	FailReason string      `json:"failReason,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
}

type Service interface {
	// Create flow: validate -> price via catalog -> inventory.Reserve -> payment.Charge ->
	// persist confirmed + notify. Payment failure -> inventory.Release (compensation), persist failed.
	Create(ctx context.Context, in CreateInput) (Order, error)
	Get(ctx context.Context, id string) (Order, error)
}

// Constructor contract:
//   func New(pool *pgxpool.Pool, c catalog.Service, i inventory.Service, p payment.Service, n notification.Service) *Module
//   func (m *Module) Register(mux *http.ServeMux)  // POST /orders (201; 409 out_of_stock; 402 payment_failed), GET /orders/{id}
//   exported `Migrations fs.FS`.

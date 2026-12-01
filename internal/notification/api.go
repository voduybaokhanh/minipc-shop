// Package notification stores simulated emails. Owns schema "notification".
package notification

import "context"

type Service interface {
	// Notify records a message (kind e.g. "order_confirmed", "order_failed"). Best-effort for callers.
	Notify(ctx context.Context, orderID, kind string) error
}

// Constructor contract:
//   func New(pool *pgxpool.Pool) *Module           // implements Service
//   func (m *Module) Register(mux *http.ServeMux)  // GET /notifications?orderId=
//   exported `Migrations fs.FS`.

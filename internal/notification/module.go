package notification

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Message struct {
	ID        int64     `json:"id"`
	OrderID   string    `json:"orderId"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"createdAt"`
}

type Module struct{ pool *pgxpool.Pool }

var _ Service = (*Module)(nil)

func New(pool *pgxpool.Pool) *Module { return &Module{pool: pool} }

func (m *Module) Notify(ctx context.Context, orderID, kind string) error {
	return m.notify(ctx, m.pool, orderID, kind)
}

// NotifyTx is Notify inside the caller's transaction (event consumer inbox tx).
func (m *Module) NotifyTx(ctx context.Context, tx pgx.Tx, orderID, kind string) error {
	return m.notify(ctx, tx, orderID, kind)
}

// execer is satisfied by both *pgxpool.Pool and pgx.Tx.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (m *Module) notify(ctx context.Context, q execer, orderID, kind string) error {
	if orderID == "" || kind == "" {
		return fmt.Errorf("notification: orderID and kind are required")
	}
	if _, err := q.Exec(ctx, `INSERT INTO messages (order_id, kind) VALUES ($1,$2)`, orderID, kind); err != nil {
		return fmt.Errorf("notification insert %s/%s: %w", orderID, kind, err)
	}
	return nil
}

func (m *Module) listByOrder(ctx context.Context, orderID string) ([]Message, error) {
	rows, err := m.pool.Query(ctx, `SELECT id, order_id, kind, created_at FROM messages WHERE order_id = $1 ORDER BY id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("notification list %s: %w", orderID, err)
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var x Message
		if err := rows.Scan(&x.ID, &x.OrderID, &x.Kind, &x.CreatedAt); err != nil {
			return nil, fmt.Errorf("notification scan: %w", err)
		}
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notification rows: %w", err)
	}
	return out, nil
}

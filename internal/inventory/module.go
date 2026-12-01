package inventory

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidItems   = errors.New("inventory: invalid items")
	ErrUnknownProduct = errors.New("inventory: unknown product")
)

type Module struct{ pool *pgxpool.Pool }

var _ Service = (*Module)(nil)

func New(pool *pgxpool.Pool) *Module { return &Module{pool: pool} }

// normalize merges duplicate product IDs and sorts by ID. Every writer locks stock rows in
// this same order, so concurrent Reserve/Release calls cannot deadlock.
func normalize(items []Item) ([]Item, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: empty", ErrInvalidItems)
	}
	sum := map[string]int{}
	for _, it := range items {
		if it.ProductID == "" || it.Quantity < 1 {
			return nil, fmt.Errorf("%w: productId required and quantity must be >= 1", ErrInvalidItems)
		}
		sum[it.ProductID] += it.Quantity
	}
	out := make([]Item, 0, len(sum))
	for id, q := range sum {
		out = append(out, Item{id, q})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ProductID < out[j].ProductID })
	return out, nil
}

func (m *Module) Reserve(ctx context.Context, orderID string, items []Item) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("inventory reserve begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	if err := m.ReserveTx(ctx, tx, orderID, items); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("inventory reserve commit %s: %w", orderID, err)
	}
	return nil
}

// ReserveTx is Reserve inside the caller's transaction (used by the event consumer so the
// reservation, the inbox row and the outbox event commit together). On any error the tx may hold
// partial writes: callers that want to continue in the same tx (e.g. to write a StockRejected
// outbox row) must call it inside a savepoint (tx.Begin) and roll that back.
func (m *Module) ReserveTx(ctx context.Context, tx pgx.Tx, orderID string, items []Item) error {
	if orderID == "" {
		return fmt.Errorf("%w: orderID required", ErrInvalidItems)
	}
	sorted, err := normalize(items)
	if err != nil {
		return err
	}
	for i, it := range sorted {
		// The PK insert doubles as the idempotency guard: a concurrent duplicate blocks here
		// until the first commits, then sees 0 rows.
		tag, err := tx.Exec(ctx, `INSERT INTO reservations (order_id, product_id, quantity) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`,
			orderID, it.ProductID, it.Quantity)
		if err != nil {
			return fmt.Errorf("inventory reserve insert %s/%s: %w", orderID, it.ProductID, err)
		}
		if tag.RowsAffected() == 0 {
			if i == 0 {
				return nil // already reserved: no-op success
			}
			return fmt.Errorf("inventory reserve %s: partial reservation conflict on %s", orderID, it.ProductID)
		}
		tag, err = tx.Exec(ctx, `UPDATE stock SET quantity = quantity - $2 WHERE product_id = $1 AND quantity >= $2`,
			it.ProductID, it.Quantity)
		if err != nil {
			return fmt.Errorf("inventory reserve decrement %s: %w", it.ProductID, err)
		}
		if tag.RowsAffected() == 0 {
			return ErrInsufficientStock // unknown product is also reported as insufficient
		}
	}
	return nil
}

func (m *Module) Release(ctx context.Context, orderID string) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("inventory release begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck // no-op after commit

	if err := m.ReleaseTx(ctx, tx, orderID); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("inventory release commit %s: %w", orderID, err)
	}
	return nil
}

// ReleaseTx is Release inside the caller's transaction.
func (m *Module) ReleaseTx(ctx context.Context, tx pgx.Tx, orderID string) error {
	// Removing reservations with RETURNING makes release idempotent: a concurrent second call finds no rows.
	rows, err := tx.Query(ctx, `DELETE FROM reservations WHERE order_id = $1 RETURNING product_id, quantity`, orderID)
	if err != nil {
		return fmt.Errorf("inventory release remove %s: %w", orderID, err)
	}
	var items []Item
	for rows.Next() {
		var it Item
		if err := rows.Scan(&it.ProductID, &it.Quantity); err != nil {
			rows.Close()
			return fmt.Errorf("inventory release scan %s: %w", orderID, err)
		}
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("inventory release rows %s: %w", orderID, err)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ProductID < items[j].ProductID })
	for _, it := range items {
		if _, err := tx.Exec(ctx, `UPDATE stock SET quantity = quantity + $2 WHERE product_id = $1`, it.ProductID, it.Quantity); err != nil {
			return fmt.Errorf("inventory release restock %s: %w", it.ProductID, err)
		}
	}
	return nil
}

func (m *Module) Available(ctx context.Context, productID string) (int, error) {
	var q int
	err := m.pool.QueryRow(ctx, `SELECT quantity FROM stock WHERE product_id = $1`, productID).Scan(&q)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, ErrUnknownProduct
	}
	if err != nil {
		return 0, fmt.Errorf("inventory available %q: %w", productID, err)
	}
	return q, nil
}

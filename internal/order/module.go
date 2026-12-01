package order

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"minipc-shop/internal/catalog"
	"minipc-shop/internal/inventory"
	"minipc-shop/internal/notification"
	"minipc-shop/internal/payment"
)

const (
	maxLines          = 20
	maxQty            = 100
	pgUniqueViolation = "23505"
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Module struct {
	pool *pgxpool.Pool
	cat  catalog.Service
	inv  inventory.Service
	pay  payment.Service
	not  notification.Service
}

var _ Service = (*Module)(nil)

func New(pool *pgxpool.Pool, c catalog.Service, i inventory.Service, p payment.Service, n notification.Service) *Module {
	return &Module{pool: pool, cat: c, inv: i, pay: p, not: n}
}

// normalize validates input and merges duplicate product lines (first-seen order kept).
func normalize(in CreateInput) ([]LineInput, error) {
	if strings.TrimSpace(in.CustomerID) == "" {
		return nil, fmt.Errorf("%w: customerId required", ErrInvalidInput)
	}
	if strings.TrimSpace(in.IdempotencyKey) == "" {
		return nil, fmt.Errorf("%w: idempotencyKey required", ErrInvalidInput)
	}
	if len(in.Items) < 1 || len(in.Items) > maxLines {
		return nil, fmt.Errorf("%w: items must have 1..%d lines", ErrInvalidInput, maxLines)
	}
	idx := map[string]int{}
	var out []LineInput
	for _, l := range in.Items {
		if l.ProductID == "" {
			return nil, fmt.Errorf("%w: productId required", ErrInvalidInput)
		}
		if l.Quantity < 1 || l.Quantity > maxQty {
			return nil, fmt.Errorf("%w: quantity must be 1..%d", ErrInvalidInput, maxQty)
		}
		if i, ok := idx[l.ProductID]; ok {
			out[i].Quantity += l.Quantity
			if out[i].Quantity > maxQty {
				return nil, fmt.Errorf("%w: merged quantity for %s exceeds %d", ErrInvalidInput, l.ProductID, maxQty)
			}
			continue
		}
		idx[l.ProductID] = len(out)
		out = append(out, l)
	}
	return out, nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func (m *Module) Create(ctx context.Context, in CreateInput) (Order, error) {
	lines, err := normalize(in)
	if err != nil {
		return Order{}, err
	}

	if o, err := m.findByKey(ctx, in.IdempotencyKey); err == nil {
		return replay(o)
	} else if !errors.Is(err, ErrNotFound) {
		return Order{}, err
	}

	var total int64
	reserve := make([]inventory.Item, 0, len(lines))
	prices := make([]int64, len(lines))
	for i, l := range lines {
		p, err := m.cat.Get(ctx, l.ProductID)
		if errors.Is(err, catalog.ErrNotFound) {
			return Order{}, fmt.Errorf("%w: unknown product %s", ErrInvalidInput, l.ProductID)
		}
		if err != nil {
			return Order{}, fmt.Errorf("order: price %s: %w", l.ProductID, err)
		}
		prices[i] = p.PriceCents
		total += p.PriceCents * int64(l.Quantity)
		reserve = append(reserve, inventory.Item{ProductID: l.ProductID, Quantity: l.Quantity})
	}

	id, err := newUUID()
	if err != nil {
		return Order{}, fmt.Errorf("order: allocate id: %w", err)
	}

	if err := m.inv.Reserve(ctx, id, reserve); err != nil {
		if errors.Is(err, inventory.ErrInsufficientStock) {
			return Order{}, ErrOutOfStock
		}
		return Order{}, fmt.Errorf("order: reserve: %w", err)
	}

	o := Order{ID: id, CustomerID: in.CustomerID, TotalCents: total, Items: lines}
	if _, err := m.pay.Charge(ctx, id, total, in.IdempotencyKey); err != nil {
		if !errors.Is(err, payment.ErrDeclined) {
			// Unknown outcome: keep stock reserved rather than risk releasing a charged order.
			return Order{}, fmt.Errorf("order: charge: %w", err)
		}
		if rerr := m.inv.Release(ctx, id); rerr != nil {
			return Order{}, fmt.Errorf("order: compensate release after decline: %w", rerr)
		}
		o.Status, o.FailReason = "failed", err.Error()
		stored, serr := m.persist(ctx, o, in.IdempotencyKey, prices)
		if serr != nil {
			return Order{}, serr
		}
		m.notify(ctx, stored.ID, "order_failed")
		return stored, ErrPaymentFailed
	}

	o.Status = "confirmed"
	stored, err := m.persist(ctx, o, in.IdempotencyKey, prices)
	if err != nil {
		return Order{}, err
	}
	m.notify(ctx, stored.ID, "order_confirmed")
	return stored, nil
}

func replay(o Order) (Order, error) {
	if o.Status == "failed" {
		return o, ErrPaymentFailed
	}
	return o, nil
}

// persist inserts order+items atomically. On an idempotency-key race the loser releases its
// reservation (payment is idempotent on the key, so no double charge) and returns the winner.
func (m *Module) persist(ctx context.Context, o Order, key string, prices []int64) (Order, error) {
	err := m.insert(ctx, o, key, prices)
	if err == nil {
		return m.Get(ctx, o.ID)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == "orders_idempotency_key_key" {
		if rerr := m.inv.Release(ctx, o.ID); rerr != nil {
			slog.Error("order.race_release_failed", "orderId", o.ID, "err", rerr.Error())
		}
		w, ferr := m.findByKey(ctx, key)
		if ferr != nil {
			return Order{}, fmt.Errorf("order: re-read after key race: %w", ferr)
		}
		return w, nil
	}
	return Order{}, err
}

func (m *Module) insert(ctx context.Context, o Order, key string, prices []int64) error {
	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("order: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx,
		`INSERT INTO orders (id, customer_id, status, total_cents, fail_reason, idempotency_key)
		 VALUES ($1, $2, $3, $4, $5, $6)`,
		o.ID, o.CustomerID, o.Status, o.TotalCents, o.FailReason, key); err != nil {
		return fmt.Errorf("order: insert order: %w", err)
	}
	for i, l := range o.Items {
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_items (order_id, product_id, quantity, unit_price_cents) VALUES ($1, $2, $3, $4)`,
			o.ID, l.ProductID, l.Quantity, prices[i]); err != nil {
			return fmt.Errorf("order: insert item: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("order: commit: %w", err)
	}
	return nil
}

func (m *Module) notify(ctx context.Context, id, kind string) {
	if err := m.not.Notify(ctx, id, kind); err != nil {
		slog.Warn("order.notify_failed", "orderId", id, "kind", kind, "err", err.Error())
	}
}

func (m *Module) Get(ctx context.Context, id string) (Order, error) {
	if !uuidRe.MatchString(id) {
		return Order{}, fmt.Errorf("%w: id is not a uuid", ErrInvalidInput)
	}
	return m.load(ctx, `WHERE id = $1`, id)
}

func (m *Module) findByKey(ctx context.Context, key string) (Order, error) {
	return m.load(ctx, `WHERE idempotency_key = $1`, key)
}

// where is a fixed literal chosen by the two callers above, never user input.
func (m *Module) load(ctx context.Context, where string, arg string) (Order, error) {
	var o Order
	err := m.pool.QueryRow(ctx,
		`SELECT id::text, customer_id, status, total_cents, fail_reason, created_at FROM orders `+where, arg).
		Scan(&o.ID, &o.CustomerID, &o.Status, &o.TotalCents, &o.FailReason, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("order: load: %w", err)
	}
	rows, err := m.pool.Query(ctx,
		`SELECT product_id, quantity FROM order_items WHERE order_id = $1 ORDER BY product_id`, o.ID)
	if err != nil {
		return Order{}, fmt.Errorf("order: load items: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var l LineInput
		if err := rows.Scan(&l.ProductID, &l.Quantity); err != nil {
			return Order{}, fmt.Errorf("order: scan item: %w", err)
		}
		o.Items = append(o.Items, l)
	}
	if err := rows.Err(); err != nil {
		return Order{}, fmt.Errorf("order: items rows: %w", err)
	}
	return o, nil
}

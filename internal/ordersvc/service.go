// Package ordersvc is the async order microservice: POST /orders only records a pending
// order + OrderCreated; the saga events from inventory/payment settle it.
package ordersvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"minipc-shop/internal/platform/mq"
	"minipc-shop/internal/platform/resilience"
)

const pgUniqueViolation = "23505"

var (
	ErrNotFound    = errors.New("order: not found")
	ErrUnavailable = errors.New("order: catalog unavailable")
	uuidRe         = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

type Order struct {
	ID         string      `json:"id"`
	CustomerID string      `json:"customerId"`
	Status     string      `json:"status"` // pending | confirmed | failed
	TotalCents int64       `json:"totalCents"`
	Items      []LineInput `json:"items"`
	FailReason string      `json:"failReason,omitempty"`
	CreatedAt  time.Time   `json:"createdAt"`
}

type Service struct {
	pool       *pgxpool.Pool
	catalogURL string
	catalog    *resilience.Client
}

func New(pool *pgxpool.Pool, catalogURL string) *Service {
	return &Service{pool: pool, catalogURL: catalogURL, catalog: resilience.New(resilience.Config{Name: "catalog", AttemptTimeout: 2 * time.Second})}
}

// Create returns (order, created). created=false means an existing order for the key was replayed.
func (s *Service) Create(ctx context.Context, in CreateInput) (Order, bool, error) {
	lines, err := normalize(in)
	if err != nil {
		return Order{}, false, err
	}
	if o, err := s.load(ctx, `WHERE idempotency_key = $1`, in.IdempotencyKey); err == nil {
		return o, false, nil
	} else if !errors.Is(err, ErrNotFound) {
		return Order{}, false, err
	}

	prices := make([]int64, len(lines))
	var total int64
	for i, l := range lines {
		p, err := s.price(ctx, l.ProductID)
		if err != nil {
			return Order{}, false, err
		}
		prices[i] = p
		total += p * int64(l.Quantity)
	}
	id, err := newUUID()
	if err != nil {
		return Order{}, false, fmt.Errorf("order: allocate id: %w", err)
	}

	if err := s.insert(ctx, id, in, lines, prices, total); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == "orders_idempotency_key_key" {
			o, ferr := s.load(ctx, `WHERE idempotency_key = $1`, in.IdempotencyKey)
			if ferr != nil {
				return Order{}, false, fmt.Errorf("order: re-read after key race: %w", ferr)
			}
			return o, false, nil
		}
		return Order{}, false, err
	}
	slog.Info("order.created", "orderId", id, "customerId", in.CustomerID, "totalCents", total)
	o, err := s.load(ctx, `WHERE id = $1`, id)
	return o, true, err
}

// price fetches the unit price from catalog (retry + circuit breaker inside the client).
// 404 -> invalid input; anything else -> ErrUnavailable.
func (s *Service) price(ctx context.Context, productID string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.catalogURL+"/products/"+url.PathEscape(productID), nil)
	if err != nil {
		return 0, fmt.Errorf("order: build catalog request: %w", err)
	}
	resp, err := s.catalog.Do(ctx, req)
	if errors.Is(err, resilience.ErrCircuitOpen) {
		slog.Warn("order.catalog.circuit_open", "productId", productID)
		return 0, ErrUnavailable
	}
	if err != nil {
		slog.Error("order.catalog.failed", "productId", productID, "err", err.Error())
		return 0, ErrUnavailable
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return 0, fmt.Errorf("%w: unknown product %s", ErrInvalidInput, productID)
	case resp.StatusCode != http.StatusOK:
		slog.Error("order.catalog.failed", "productId", productID, "status", resp.StatusCode)
		return 0, ErrUnavailable
	}
	var body struct {
		Data struct {
			PriceCents int64 `json:"priceCents"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		slog.Error("order.catalog.bad_body", "productId", productID, "err", err.Error())
		return 0, ErrUnavailable
	}
	// A missing or zero price would silently create a free order, so treat it as a bad upstream reply.
	if body.Data.PriceCents <= 0 {
		slog.Error("order.catalog.bad_price", "productId", productID, "priceCents", body.Data.PriceCents)
		return 0, ErrUnavailable
	}
	return body.Data.PriceCents, nil
}

func (s *Service) insert(ctx context.Context, id string, in CreateInput, lines []LineInput, prices []int64, total int64) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("order: begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx,
		`INSERT INTO orders (id, customer_id, status, total_cents, idempotency_key) VALUES ($1, $2, 'pending', $3, $4)`,
		id, in.CustomerID, total, in.IdempotencyKey); err != nil {
		return fmt.Errorf("order: insert order: %w", err)
	}
	items := make([]mq.Item, len(lines))
	for i, l := range lines {
		if _, err := tx.Exec(ctx,
			`INSERT INTO order_items (order_id, product_id, quantity, unit_price_cents) VALUES ($1, $2, $3, $4)`,
			id, l.ProductID, l.Quantity, prices[i]); err != nil {
			return fmt.Errorf("order: insert item: %w", err)
		}
		items[i] = mq.Item{ProductID: l.ProductID, Quantity: l.Quantity}
	}
	if err := mq.AddOutbox(ctx, tx, mq.TypeOrderCreated, mq.OrderCreated{
		OrderID: id, CustomerID: in.CustomerID, Items: items, TotalCents: total}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("order: commit: %w", err)
	}
	return nil
}

func (s *Service) Get(ctx context.Context, id string) (Order, error) {
	if !uuidRe.MatchString(id) {
		return Order{}, fmt.Errorf("%w: id is not a uuid", ErrInvalidInput)
	}
	return s.load(ctx, `WHERE id = $1`, id)
}

// where is a fixed literal chosen by the callers above, never user input.
func (s *Service) load(ctx context.Context, where string, arg string) (Order, error) {
	var o Order
	err := s.pool.QueryRow(ctx,
		`SELECT id::text, customer_id, status, total_cents, fail_reason, created_at FROM orders `+where, arg).
		Scan(&o.ID, &o.CustomerID, &o.Status, &o.TotalCents, &o.FailReason, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	if err != nil {
		return Order{}, fmt.Errorf("order: load: %w", err)
	}
	rows, err := s.pool.Query(ctx,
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

// HandleEvent runs inside the inbox tx. The UPDATE ... WHERE status='pending' RETURNING makes
// duplicate/late events no-ops (0 rows) and yields customer_id for the outbox payload atomically.
func (s *Service) HandleEvent(ctx context.Context, tx pgx.Tx, ev mq.Event) error {
	t, err := decide(ev)
	if err != nil {
		return err
	}
	var customerID string
	err = tx.QueryRow(ctx,
		`UPDATE orders SET status = $2, fail_reason = $3, updated_at = now()
		 WHERE id = $1 AND status = 'pending' RETURNING customer_id`,
		t.orderID, t.status, t.reason).Scan(&customerID)
	if errors.Is(err, pgx.ErrNoRows) {
		slog.Info("order.transition.skipped", "orderId", t.orderID, "event", ev.Type, "eventId", ev.ID)
		return nil
	}
	if err != nil {
		return fmt.Errorf("order: transition %s: %w", t.orderID, err)
	}
	slog.Info("order.transition", "orderId", t.orderID, "status", t.status, "event", ev.Type)
	if t.status == StatusConfirmed {
		return mq.AddOutbox(ctx, tx, mq.TypeOrderConfirmed, mq.OrderConfirmed{OrderID: t.orderID, CustomerID: customerID})
	}
	return mq.AddOutbox(ctx, tx, mq.TypeOrderFailed, mq.OrderFailed{OrderID: t.orderID, CustomerID: customerID, Reason: t.reason})
}

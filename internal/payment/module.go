package payment

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const statusRefunded = "refunded"

type Module struct {
	pool      *pgxpool.Pool
	failRate  float64
	latencyMS int
}

var _ Service = (*Module)(nil)

func New(pool *pgxpool.Pool, failRate float64, latencyMS int) *Module {
	return &Module{pool: pool, failRate: failRate, latencyMS: latencyMS}
}

func (m *Module) Charge(ctx context.Context, orderID string, amountCents int64, idempotencyKey string) (Result, error) {
	return m.charge(ctx, m.pool, orderID, amountCents, idempotencyKey)
}

// ChargeTx is Charge inside the caller's transaction (event consumer: payment row, inbox row and
// outbox event commit together). The simulated latency elapses inside that tx, holding one pooled
// connection; no row locks are held except the caller's uncommitted inbox row.
func (m *Module) ChargeTx(ctx context.Context, tx pgx.Tx, orderID string, amountCents int64, idempotencyKey string) (Result, error) {
	return m.charge(ctx, tx, orderID, amountCents, idempotencyKey)
}

// rowQuerier is satisfied by both *pgxpool.Pool and pgx.Tx.
type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (m *Module) charge(ctx context.Context, q rowQuerier, orderID string, amountCents int64, idempotencyKey string) (Result, error) {
	if orderID == "" || idempotencyKey == "" || amountCents <= 0 {
		return Result{}, fmt.Errorf("payment: orderID, idempotencyKey and positive amountCents are required")
	}
	// Replays return the stored result without simulated latency or a new failure roll.
	var res Result
	err := q.QueryRow(ctx, `SELECT id, status FROM payments WHERE idempotency_key = $1`, idempotencyKey).
		Scan(&res.PaymentID, &res.Status)
	if err == nil {
		if res.Status == statusRefunded {
			return Result{}, ErrCancelled
		}
		return res, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Result{}, fmt.Errorf("payment lookup %q: %w", idempotencyKey, err)
	}

	if m.latencyMS > 0 {
		t := time.NewTimer(time.Duration(m.latencyMS) * time.Millisecond)
		select {
		case <-ctx.Done():
			t.Stop()
			return Result{}, fmt.Errorf("payment charge: %w", ctx.Err())
		case <-t.C:
		}
	}
	if m.failRate > 0 && rand.Float64() < m.failRate {
		return Result{}, ErrDeclined
	}

	// The advisory lock serialises with RefundTx for this order until commit: either the refund
	// runs first and the tombstone is seen here, or it waits and then sees this committed charge.
	// (Only effective inside a tx; the pool path has no tx to hold it.)
	var locked bool
	if err := q.QueryRow(ctx, `SELECT true FROM (SELECT pg_advisory_xact_lock(hashtext($1))) l`, orderID).Scan(&locked); err != nil {
		return Result{}, fmt.Errorf("payment lock %q: %w", orderID, err)
	}
	var cancelled bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_cancels WHERE order_id = $1)`, orderID).Scan(&cancelled); err != nil {
		return Result{}, fmt.Errorf("payment cancel check %q: %w", orderID, err)
	}
	if cancelled {
		return Result{}, ErrCancelled
	}

	// The no-op DO UPDATE lets RETURNING yield the winner's row when a concurrent call used the same key.
	err = q.QueryRow(ctx, `INSERT INTO payments (idempotency_key, order_id, amount_cents, status)
		VALUES ($1,$2,$3,'succeeded')
		ON CONFLICT (idempotency_key) DO UPDATE SET idempotency_key = EXCLUDED.idempotency_key
		RETURNING id, status`, idempotencyKey, orderID, amountCents).Scan(&res.PaymentID, &res.Status)
	if err != nil {
		return Result{}, fmt.Errorf("payment insert %q: %w", idempotencyKey, err)
	}
	return res, nil
}

// RefundTx compensates an order that failed (e.g. timeout) inside the caller's tx. It always writes
// the cancel tombstone so a later charge is refused, and flips an existing succeeded charge to
// refunded. refunded=false means no charge existed or it was already refunded (idempotent).
// Refund is a state change only; the simulated gateway has no call to make.
func (m *Module) RefundTx(ctx context.Context, tx pgx.Tx, orderID string) (paymentID string, refunded bool, err error) {
	if orderID == "" {
		return "", false, fmt.Errorf("payment: orderID is required")
	}
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, orderID); err != nil {
		return "", false, fmt.Errorf("payment lock %q: %w", orderID, err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO payment_cancels (order_id) VALUES ($1) ON CONFLICT DO NOTHING`, orderID); err != nil {
		return "", false, fmt.Errorf("payment cancel %q: %w", orderID, err)
	}
	err = tx.QueryRow(ctx, `UPDATE payments SET status = 'refunded', refunded_at = now()
		WHERE order_id = $1 AND status = 'succeeded' RETURNING id`, orderID).Scan(&paymentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("payment refund %q: %w", orderID, err)
	}
	return paymentID, true, nil
}

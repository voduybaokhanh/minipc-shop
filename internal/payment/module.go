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
	if orderID == "" || idempotencyKey == "" || amountCents <= 0 {
		return Result{}, fmt.Errorf("payment: orderID, idempotencyKey and positive amountCents are required")
	}
	// Replays return the stored result without simulated latency or a new failure roll.
	var res Result
	err := m.pool.QueryRow(ctx, `SELECT id, status FROM payments WHERE idempotency_key = $1`, idempotencyKey).
		Scan(&res.PaymentID, &res.Status)
	if err == nil {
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

	// The no-op DO UPDATE lets RETURNING yield the winner's row when a concurrent call used the same key.
	err = m.pool.QueryRow(ctx, `INSERT INTO payments (idempotency_key, order_id, amount_cents, status)
		VALUES ($1,$2,$3,'succeeded')
		ON CONFLICT (idempotency_key) DO UPDATE SET idempotency_key = EXCLUDED.idempotency_key
		RETURNING id, status`, idempotencyKey, orderID, amountCents).Scan(&res.PaymentID, &res.Status)
	if err != nil {
		return Result{}, fmt.Errorf("payment insert %q: %w", idempotencyKey, err)
	}
	return res, nil
}

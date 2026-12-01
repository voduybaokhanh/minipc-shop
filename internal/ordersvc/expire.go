package ordersvc

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"minipc-shop/internal/platform/mq"
)

const reasonTimeout = "timeout"

// DurationFromEnv reads a Go duration env var; unset -> def, invalid or <=0 -> error (fail at boot).
func DurationFromEnv(name string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("%s=%q: want a positive Go duration (e.g. 15m)", name, v)
	}
	return d, nil
}

// RunExpirer fails orders stuck in pending (saga event lost: DLQ, payment dead) until ctx ends.
// Known gap: payment may still charge after the order timed out; no compensation/refund exists.
func (s *Service) RunExpirer(ctx context.Context, interval, timeout time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n, err := s.expirePending(ctx, timeout)
			if err != nil {
				slog.Error("order.expire_failed", "err", err.Error())
			} else if n > 0 {
				slog.Info("order.expired", "count", n, "timeout", timeout.String())
			}
		}
	}
}

// expirePending is one tx. SKIP LOCKED lets replicas split the rows instead of blocking each other;
// status='pending' guard keeps late saga events (HandleEvent) as no-ops.
func (s *Service) expirePending(ctx context.Context, timeout time.Duration) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("order: expire begin: %w", err)
	}
	defer tx.Rollback(ctx)

	rows, err := tx.Query(ctx,
		`WITH stale AS (
		   SELECT id FROM orders
		   WHERE status = $1 AND created_at < now() - $2::interval
		   FOR UPDATE SKIP LOCKED)
		 UPDATE orders o SET status = $3, fail_reason = $4, updated_at = now()
		 FROM stale WHERE o.id = stale.id
		 RETURNING o.id::text, o.customer_id`,
		StatusPending, timeout, StatusFailed, reasonTimeout)
	if err != nil {
		return 0, fmt.Errorf("order: expire update: %w", err)
	}
	var failed []mq.OrderFailed
	for rows.Next() {
		f := mq.OrderFailed{Reason: reasonTimeout}
		if err := rows.Scan(&f.OrderID, &f.CustomerID); err != nil {
			rows.Close()
			return 0, fmt.Errorf("order: expire scan: %w", err)
		}
		failed = append(failed, f)
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("order: expire rows: %w", err)
	}
	for _, f := range failed {
		if err := mq.AddOutbox(ctx, tx, mq.TypeOrderFailed, f); err != nil {
			return 0, fmt.Errorf("order: expire outbox %s: %w", f.OrderID, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("order: expire commit: %w", err)
	}
	return len(failed), nil
}

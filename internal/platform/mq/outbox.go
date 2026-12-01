package mq

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"

	"minipc-shop/internal/platform/metrics"
)

// OutboxSQL and InboxSQL are the tables every publishing/consuming service must create in
// its own migrations (copy verbatim into 00x_events.sql). Publishing services also apply
// 003_outbox_trace.sql, which adds the nullable outbox.traceparent column.
const OutboxSQL = `
CREATE TABLE IF NOT EXISTS outbox (
  id           text PRIMARY KEY,
  type         text NOT NULL,
  payload      jsonb NOT NULL,
  created_at   timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz
);
CREATE INDEX IF NOT EXISTS outbox_unpublished_idx ON outbox (created_at) WHERE published_at IS NULL;`

const InboxSQL = `
CREATE TABLE IF NOT EXISTS processed_events (
  event_id     text PRIMARY KEY,
  processed_at timestamptz NOT NULL DEFAULT now()
);`

func NewID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// AddOutbox writes an event in the caller's transaction, so the state change and the
// event commit or roll back together. This is what prevents lost events.
func AddOutbox(ctx context.Context, tx pgx.Tx, eventType string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("outbox marshal %s: %w", eventType, err)
	}
	// Stored in its own column so existing rows and payload shapes stay valid.
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	if _, err := tx.Exec(ctx,
		`INSERT INTO outbox (id, type, payload, traceparent) VALUES ($1, $2, $3, NULLIF($4, ''))`,
		NewID(), eventType, payload, carrier.Get("traceparent")); err != nil {
		return fmt.Errorf("outbox insert %s: %w", eventType, err)
	}
	return nil
}

// RunRelay polls the outbox and publishes with broker confirms until ctx ends.
// Delivery is at-least-once: a crash between publish and mark re-sends, consumers dedupe via inbox.
func RunRelay(ctx context.Context, pool *pgxpool.Pool, pub *Publisher, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	gauge := time.NewTicker(5 * time.Second)
	defer gauge.Stop()
	metrics.RefreshOutbox(ctx, pool)
	for {
		select {
		case <-ctx.Done():
			return
		case <-gauge.C:
			metrics.RefreshOutbox(ctx, pool)
		case <-t.C:
			if err := relayOnce(ctx, pool, pub); err != nil && ctx.Err() == nil {
				slog.Error("outbox.relay.failed", "err", err.Error())
			}
		}
	}
}

func relayOnce(ctx context.Context, pool *pgxpool.Pool, pub *Publisher) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("relay begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	rows, err := tx.Query(ctx, `SELECT id, type, payload, traceparent FROM outbox
		WHERE published_at IS NULL ORDER BY created_at LIMIT 100 FOR UPDATE SKIP LOCKED`)
	if err != nil {
		return fmt.Errorf("relay select: %w", err)
	}
	var batch []struct {
		ev Event
	}
	for rows.Next() {
		var id, typ string
		var payload []byte
		var tp *string
		if err := rows.Scan(&id, &typ, &payload, &tp); err != nil {
			rows.Close()
			return fmt.Errorf("relay scan: %w", err)
		}
		ev := Event{ID: id, Type: typ, OccurredAt: time.Now().UTC(), Data: payload}
		if tp != nil {
			ev.Traceparent = *tp
		}
		batch = append(batch, struct{ ev Event }{ev})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("relay rows: %w", err)
	}
	for _, b := range batch {
		if err := pub.Publish(ctx, b.ev); err != nil {
			return fmt.Errorf("relay publish %s: %w", b.ev.ID, err)
		}
		if _, err := tx.Exec(ctx, `UPDATE outbox SET published_at = now() WHERE id = $1`, b.ev.ID); err != nil {
			return fmt.Errorf("relay mark %s: %w", b.ev.ID, err)
		}
	}
	return tx.Commit(ctx)
}

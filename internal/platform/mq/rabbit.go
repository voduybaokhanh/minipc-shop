package mq

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"minipc-shop/internal/platform/metrics"
)

// Dial retries because RabbitMQ may still be starting when the service boots.
func Dial(ctx context.Context, url string) (*amqp.Connection, error) {
	var lastErr error
	for i := 0; i < 30; i++ {
		conn, err := amqp.Dial(url)
		if err == nil {
			return conn, nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	return nil, fmt.Errorf("rabbitmq dial: %w", lastErr)
}

type Publisher struct {
	ch *amqp.Channel
	// confirms is read synchronously per publish; Publish is not goroutine-safe by design
	// (the relay is the single publisher in each service).
	confirms chan amqp.Confirmation
}

func NewPublisher(conn *amqp.Connection) (*Publisher, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("publisher channel: %w", err)
	}
	if err := ch.ExchangeDeclare(Exchange, "topic", true, false, false, false, nil); err != nil {
		return nil, fmt.Errorf("declare exchange: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		return nil, fmt.Errorf("confirm mode: %w", err)
	}
	return &Publisher{ch: ch, confirms: ch.NotifyPublish(make(chan amqp.Confirmation, 1))}, nil
}

func (p *Publisher) Publish(ctx context.Context, ev Event) error {
	body, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	if err := p.ch.PublishWithContext(ctx, Exchange, ev.Type, false, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent, MessageId: ev.ID, Body: body,
	}); err != nil {
		return err
	}
	select {
	case c := <-p.confirms:
		if !c.Ack {
			return fmt.Errorf("broker nacked event %s", ev.ID)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(5 * time.Second):
		return fmt.Errorf("broker confirm timeout for event %s", ev.ID)
	}
}

// Handler runs inside the inbox transaction: write state and AddOutbox on tx, return error to retry.
type Handler func(ctx context.Context, tx pgx.Tx, ev Event) error

const (
	maxAttempts    = 5
	attemptsHeader = "x-attempts"
	retryDelayMs   = 2000
)

// attemptsOf reads the retry counter carried on the message; it survives restarts
// (unlike an in-memory map) because it travels with the message through the retry queue.
func attemptsOf(h amqp.Table) int {
	switch v := h[attemptsHeader].(type) {
	case int32:
		return int(v)
	case int64:
		return int(v)
	case int:
		return v
	}
	return 0
}

// publishConfirmed publishes to the default exchange and waits for the broker confirm, so a
// caller only acks the original delivery once the copy is safely stored.
func publishConfirmed(ctx context.Context, ch *amqp.Channel, queue string, body []byte, headers amqp.Table) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	dc, err := ch.PublishWithDeferredConfirmWithContext(ctx, "", queue, false, false, amqp.Publishing{
		ContentType: "application/json", DeliveryMode: amqp.Persistent, Headers: headers, Body: body,
	})
	if err != nil {
		return fmt.Errorf("publish to %s: %w", queue, err)
	}
	ok, err := dc.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("confirm from %s: %w", queue, err)
	}
	if !ok {
		return fmt.Errorf("broker nacked publish to %s", queue)
	}
	return nil
}

// Consume binds a durable queue to the given event types and processes messages one at a time
// with inbox dedupe. A handler error rolls back the tx; the message is republished to
// <queue>.retry (TTL delay queue that dead-letters back to <queue>) with an x-attempts header,
// and after maxAttempts it goes to <queue>.dead. Republishes use confirms: the original is acked
// only once the copy is confirmed, otherwise it is requeued so nothing is lost.
func Consume(ctx context.Context, conn *amqp.Connection, pool *pgxpool.Pool, queue string, types []string, h Handler) error {
	ch, err := conn.Channel()
	if err != nil {
		return fmt.Errorf("consumer channel: %w", err)
	}
	if err := ch.ExchangeDeclare(Exchange, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	dlq := queue + ".dead"
	retryQ := queue + ".retry"
	if _, err := ch.QueueDeclare(dlq, true, false, false, false, nil); err != nil {
		return err
	}
	// Delay without blocking the consumer: expired messages dead-letter back to the main queue.
	if _, err := ch.QueueDeclare(retryQ, true, false, false, false, amqp.Table{
		"x-message-ttl":             int32(retryDelayMs),
		"x-dead-letter-exchange":    "",
		"x-dead-letter-routing-key": queue,
	}); err != nil {
		return err
	}
	// Main queue args stay empty so queues declared by earlier versions remain compatible.
	if _, err := ch.QueueDeclare(queue, true, false, false, false, nil); err != nil {
		return err
	}
	for _, t := range types {
		if err := ch.QueueBind(queue, t, Exchange, false, nil); err != nil {
			return err
		}
	}
	if err := ch.Qos(20, 0, false); err != nil {
		return err
	}
	if err := ch.Confirm(false); err != nil {
		return fmt.Errorf("consumer confirm mode: %w", err)
	}
	msgs, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	ack := func(d amqp.Delivery) {
		if err := d.Ack(false); err != nil {
			slog.Error("mq.ack.failed", "queue", queue, "err", err.Error())
		}
	}
	nack := func(d amqp.Delivery) {
		if err := d.Nack(false, true); err != nil {
			slog.Error("mq.nack.failed", "queue", queue, "err", err.Error())
		}
	}
	go func() {
		for {
			select {
			case <-ctx.Done():
				_ = ch.Close()
				return
			case d, ok := <-msgs:
				if !ok {
					slog.Error("mq.consumer.closed", "queue", queue)
					return
				}
				var ev Event
				if err := json.Unmarshal(d.Body, &ev); err != nil {
					slog.Error("mq.bad_message", "queue", queue, "err", err.Error())
					if err := publishConfirmed(ctx, ch, dlq, d.Body, nil); err != nil {
						slog.Error("mq.dlq.publish_failed", "queue", queue, "err", err.Error())
						nack(d)
						continue
					}
					ack(d)
					continue
				}
				dup, err := consumeOne(ctx, pool, queue, ev, h)
				result := "ok"
				if dup {
					result = "duplicate"
				}
				if err != nil {
					result = "error"
				}
				metrics.EventsProcessed.WithLabelValues(metrics.Service, ev.Type, result).Inc()
				if err == nil {
					ack(d)
					continue
				}
				attempts := attemptsOf(d.Headers) + 1
				slog.Error("mq.handler.failed", "queue", queue, "eventId", ev.ID, "type", ev.Type,
					"attempt", attempts, "err", err.Error())
				target := retryQ
				if attempts >= maxAttempts {
					target = dlq
				}
				if err := publishConfirmed(ctx, ch, target, d.Body, amqp.Table{attemptsHeader: int32(attempts)}); err != nil {
					slog.Error("mq.retry.publish_failed", "queue", queue, "eventId", ev.ID, "target", target, "err", err.Error())
					nack(d)
					continue
				}
				ack(d)
			}
		}
	}()
	return nil
}

// consumeOne runs process inside a consumer span that is a child of the producer's span
// (parent taken from ev.Traceparent), so events published by h continue the same trace.
func consumeOne(ctx context.Context, pool *pgxpool.Pool, queue string, ev Event, h Handler) (bool, error) {
	if ev.Traceparent != "" {
		ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier{"traceparent": ev.Traceparent})
	}
	ctx, span := otel.Tracer("minipc-shop/mq").Start(ctx, "consume "+ev.Type, trace.WithSpanKind(trace.SpanKindConsumer))
	defer span.End()
	dup, err := process(ctx, pool, ev, h)
	if err != nil {
		span.RecordError(err)
	}
	return dup, err
}

// process reports duplicate=true when the inbox already holds ev.ID.
func process(ctx context.Context, pool *pgxpool.Pool, ev Event, h Handler) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("inbox begin: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `INSERT INTO processed_events (event_id) VALUES ($1) ON CONFLICT DO NOTHING`, ev.ID)
	if err != nil {
		return false, fmt.Errorf("inbox insert: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return true, nil // duplicate delivery: already handled, just ack
	}
	if err := h(ctx, tx, ev); err != nil {
		return false, err
	}
	return false, tx.Commit(ctx)
}

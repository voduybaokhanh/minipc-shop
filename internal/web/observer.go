package web

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"minipc-shop/internal/platform/mq"
)

// Observe feeds hub from an exclusive auto-delete queue bound with "#" to the events exchange.
// Missed events while disconnected are lost by design: this is a live view, not a consumer.
func Observe(ctx context.Context, amqpURL string, hub *Hub) {
	backoff := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := observeOnce(ctx, amqpURL, hub)
		if ctx.Err() != nil {
			return
		}
		slog.Warn("observer.disconnected", "err", errString(err))
		if time.Since(started) > 30*time.Second {
			backoff = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 30*time.Second)
	}
}

func errString(err error) string {
	if err == nil {
		return "channel closed"
	}
	return err.Error()
}

func observeOnce(ctx context.Context, url string, hub *Hub) error {
	conn, err := mq.Dial(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	if err := ch.ExchangeDeclare(mq.Exchange, "topic", true, false, false, false, nil); err != nil {
		return err
	}
	q, err := ch.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		return err
	}
	if err := ch.QueueBind(q.Name, "#", mq.Exchange, false, nil); err != nil {
		return err
	}
	msgs, err := ch.Consume(q.Name, "", true, true, false, false, nil)
	if err != nil {
		return err
	}
	slog.Info("observer.connected", "queue", q.Name)
	closed := conn.NotifyClose(make(chan *amqp.Error, 1))
	for {
		select {
		case <-ctx.Done():
			return nil
		case e := <-closed:
			if e == nil {
				return nil
			}
			return e
		case m, ok := <-msgs:
			if !ok {
				return nil
			}
			var ev mq.Event
			if err := json.Unmarshal(m.Body, &ev); err != nil {
				slog.Warn("observer.bad_message", "err", err.Error())
				continue
			}
			hub.Publish(Sanitize(ev, time.Now()))
		}
	}
}

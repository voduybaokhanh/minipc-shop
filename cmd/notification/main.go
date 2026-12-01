// Command notification is the notification microservice: consumes OrderConfirmed / OrderFailed
// and stores messages. Inbox only, it publishes nothing.
package main

import (
	"context"
	"net/http"

	"minipc-shop/internal/notification"
	"minipc-shop/internal/platform"
	"minipc-shop/internal/platform/mq"
	"minipc-shop/internal/svcrun"
)

func main() { svcrun.Exec("notification", run) }

func run(ctx context.Context) error {
	env, err := svcrun.Require("DATABASE_URL", "AMQP_URL")
	if err != nil {
		return err
	}
	addr := svcrun.Getenv("HTTP_ADDR", ":8080")

	// notification.Migrations already embeds 002_events.sql (processed_events).
	if err := platform.MigrateURL(ctx, env["DATABASE_URL"], notification.Migrations); err != nil {
		return err
	}
	pool, err := platform.NewPoolFromURL(ctx, env["DATABASE_URL"])
	if err != nil {
		return err
	}
	defer pool.Close()

	conn, err := mq.Dial(ctx, env["AMQP_URL"])
	if err != nil {
		return err
	}
	defer conn.Close()

	n := notification.New(pool)
	if err := mq.Consume(ctx, conn, pool, "notification.q",
		[]string{mq.TypeOrderConfirmed, mq.TypeOrderFailed}, handle(n)); err != nil {
		return err
	}

	mux := http.NewServeMux()
	n.Register(mux)
	return svcrun.Serve(ctx, addr, mux)
}

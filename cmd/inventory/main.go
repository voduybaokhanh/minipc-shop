// Command inventory is the inventory microservice: consumes OrderCreated / PaymentFailed / OrderFailed,
// emits StockReserved / StockRejected through the transactional outbox.
package main

import (
	"context"
	"net/http"
	"sync"
	"time"

	"minipc-shop/internal/inventory"
	"minipc-shop/internal/platform"
	"minipc-shop/internal/platform/mq"
	"minipc-shop/internal/svcrun"
)

func main() { svcrun.Exec("inventory", run) }

func run(ctx context.Context) error {
	env, err := svcrun.Require("DATABASE_URL", "AMQP_URL")
	if err != nil {
		return err
	}
	addr := svcrun.Getenv("HTTP_ADDR", ":8080")
	ctx, cancel := context.WithCancel(ctx) // also stops consumer/relay if the HTTP server dies
	defer cancel()

	// inventory.Migrations already embeds 002_events.sql (outbox + processed_events).
	if err := platform.MigrateURL(ctx, env["DATABASE_URL"], inventory.Migrations); err != nil {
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
	pub, err := mq.NewPublisher(conn)
	if err != nil {
		return err
	}

	inv := inventory.New(pool)
	if err := mq.Consume(ctx, conn, pool, "inventory.q",
		[]string{mq.TypeOrderCreated, mq.TypePaymentFailed, mq.TypeOrderFailed}, handle(inv)); err != nil {
		return err
	}

	// The relay must stop before the pool closes (deferred above), so wait for it.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); mq.RunRelay(ctx, pool, pub, 200*time.Millisecond) }()

	mux := http.NewServeMux()
	inv.Register(mux)
	err = svcrun.Serve(ctx, addr, mux)
	cancel()
	wg.Wait()
	return err
}

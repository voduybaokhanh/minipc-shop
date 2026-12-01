// Command payment is the payment microservice: consumes StockReserved (charge) and OrderFailed (refund), emits
// PaymentSucceeded / PaymentFailed / PaymentRefunded through the transactional outbox. No HTTP routes besides /healthz.
package main

import (
	"context"
	"net/http"
	"sync"
	"time"

	"minipc-shop/internal/payment"
	"minipc-shop/internal/platform"
	"minipc-shop/internal/platform/mq"
	"minipc-shop/internal/svcrun"
)

func main() { svcrun.Exec("payment", run) }

func run(ctx context.Context) error {
	env, err := svcrun.Require("DATABASE_URL", "AMQP_URL")
	if err != nil {
		return err
	}
	addr := svcrun.Getenv("HTTP_ADDR", ":8080")
	failRate, err := svcrun.ParseFailRate(svcrun.Getenv("PAYMENT_FAIL_RATE", "0"))
	if err != nil {
		return err
	}
	latencyMS, err := svcrun.ParseLatencyMS(svcrun.Getenv("PAYMENT_LATENCY_MS", "0"))
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx) // also stops consumer/relay if the HTTP server dies
	defer cancel()

	// payment.Migrations already embeds 002_events.sql (outbox + processed_events).
	if err := platform.MigrateURL(ctx, env["DATABASE_URL"], payment.Migrations); err != nil {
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

	pay := payment.New(pool, failRate, latencyMS)
	if err := mq.Consume(ctx, conn, pool, "payment.q", []string{mq.TypeStockReserved, mq.TypeOrderFailed}, handle(pay)); err != nil {
		return err
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); mq.RunRelay(ctx, pool, pub, 200*time.Millisecond) }()

	err = svcrun.Serve(ctx, addr, http.NewServeMux())
	cancel()
	wg.Wait()
	return err
}

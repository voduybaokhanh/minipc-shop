package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"minipc-shop/internal/ordersvc"
	"minipc-shop/internal/platform"
	"minipc-shop/internal/platform/metrics"
	"minipc-shop/internal/platform/mq"
	"minipc-shop/internal/platform/tracing"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe /healthz and exit (container HEALTHCHECK)")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("order.fatal", "err", err.Error())
		os.Exit(1)
	}
}

func probe() int {
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck: bad HTTP_ADDR:", err)
		return 1
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	cl := http.Client{Timeout: 3 * time.Second}
	resp, err := cl.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck failed:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck status:", resp.StatusCode)
		return 1
	}
	return 0
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	metrics.Service = "order"
	shutdownTracing, err := tracing.Init(ctx, "order")
	if err != nil {
		return err
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTracing(flushCtx); err != nil {
			slog.Warn("tracing.shutdown_failed", "err", err.Error())
		}
	}()

	httpAddr := os.Getenv("HTTP_ADDR")
	if httpAddr == "" {
		httpAddr = ":8080"
	}
	dbURL, amqpURL, catalogURL := os.Getenv("DATABASE_URL"), os.Getenv("AMQP_URL"), os.Getenv("CATALOG_URL")
	if dbURL == "" || amqpURL == "" || catalogURL == "" {
		return errors.New("DATABASE_URL, AMQP_URL and CATALOG_URL are required")
	}

	if err := platform.MigrateURL(ctx, dbURL, ordersvc.Migrations); err != nil {
		return err
	}
	pool, err := platform.NewPoolFromURL(ctx, dbURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	conn, err := mq.Dial(ctx, amqpURL)
	if err != nil {
		return err
	}
	defer conn.Close()
	pub, err := mq.NewPublisher(conn)
	if err != nil {
		return err
	}
	go mq.RunRelay(ctx, pool, pub, 200*time.Millisecond)

	expireInterval, err := ordersvc.DurationFromEnv("ORDER_EXPIRE_INTERVAL", 30*time.Second)
	if err != nil {
		return err
	}
	pendingTimeout, err := ordersvc.DurationFromEnv("ORDER_PENDING_TIMEOUT", 15*time.Minute)
	if err != nil {
		return err
	}

	svc := ordersvc.New(pool, catalogURL)
	go svc.RunExpirer(ctx, expireInterval, pendingTimeout)
	if err := mq.Consume(ctx, conn, pool, "order.q",
		[]string{mq.TypePaymentSucceeded, mq.TypePaymentFailed, mq.TypeStockRejected}, svc.HandleEvent); err != nil {
		return fmt.Errorf("consume: %w", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("GET /metrics", metrics.Handler())
	svc.Register(mux)

	srv := &http.Server{Addr: httpAddr, Handler: platform.Middleware(mux), ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	slog.Info("order.listening", "addr", httpAddr)

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
	return nil
}

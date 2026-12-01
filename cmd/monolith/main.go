package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"minipc-shop/internal/catalog"
	"minipc-shop/internal/inventory"
	"minipc-shop/internal/notification"
	"minipc-shop/internal/order"
	"minipc-shop/internal/payment"
	"minipc-shop/internal/platform"
	"minipc-shop/internal/platform/metrics"
	"minipc-shop/internal/platform/tracing"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe /healthz and exit (used by the container HEALTHCHECK)")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
	}

	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("monolith.fatal", "err", err.Error())
		os.Exit(1)
	}
}

func probe() int {
	cl := http.Client{Timeout: 3 * time.Second}
	// Same default as platform.LoadConfig, so a custom HTTP_ADDR port is probed correctly.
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

	shutdownTracing, err := tracing.Init(ctx, "monolith")
	if err != nil {
		return err
	}
	defer func() { _ = shutdownTracing(context.Background()) }()

	cfg, err := platform.LoadConfig()
	if err != nil {
		return err
	}

	migrations := map[string]fs.FS{
		"catalog":      catalog.Migrations,
		"inventory":    inventory.Migrations,
		"payment":      payment.Migrations,
		"notification": notification.Migrations,
		"order":        order.Migrations,
	}
	for module, m := range migrations {
		if err := platform.Migrate(ctx, cfg, module, m); err != nil {
			return err
		}
	}

	var pools []*pgxpool.Pool
	defer func() {
		for _, p := range pools {
			p.Close()
		}
	}()
	pool := func(module string) (*pgxpool.Pool, error) {
		p, err := platform.NewPool(ctx, cfg, module)
		if err == nil {
			pools = append(pools, p)
		}
		return p, err
	}

	pc, err := pool("catalog")
	if err != nil {
		return err
	}
	pi, err := pool("inventory")
	if err != nil {
		return err
	}
	pp, err := pool("payment")
	if err != nil {
		return err
	}
	pn, err := pool("notification")
	if err != nil {
		return err
	}
	po, err := pool("order")
	if err != nil {
		return err
	}

	cat := catalog.New(pc)
	inv := inventory.New(pi)
	pay := payment.New(pp, cfg.PaymentFailRate, cfg.PaymentLatencyMS)
	notif := notification.New(pn)
	ord := order.New(po, cat, inv, pay, notif)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("GET /metrics", metrics.Handler())
	cat.Register(mux)
	inv.Register(mux)
	notif.Register(mux)
	ord.Register(mux)

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: platform.Middleware(mux), ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	slog.Info("monolith.listening", "addr", cfg.HTTPAddr)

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

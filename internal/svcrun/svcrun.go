// Package svcrun is the process boilerplate shared by the microservice entrypoints
// (cmd/inventory, payment, notification, catalog): logging, env, healthz, graceful shutdown.
package svcrun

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
	"strconv"
	"syscall"
	"time"

	"minipc-shop/internal/platform"
	"minipc-shop/internal/platform/metrics"
	"minipc-shop/internal/platform/tracing"
)

// Exec sets up JSON logging, handles `-healthcheck`, and runs fn with a context cancelled on
// SIGINT/SIGTERM. A returned error is logged and exits 1.
func Exec(name string, fn func(ctx context.Context) error) {
	healthcheck := flag.Bool("healthcheck", false, "probe /healthz and exit (container HEALTHCHECK)")
	flag.Parse()
	if *healthcheck {
		os.Exit(probe())
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", name))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	metrics.Service = name
	shutdownTracing, err := tracing.Init(ctx, name)
	if err == nil {
		err = fn(ctx)
		flushCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		if terr := shutdownTracing(flushCtx); terr != nil {
			slog.Warn("tracing.shutdown_failed", "err", terr.Error())
		}
		cancel()
	}
	if err != nil {
		slog.Error("service.fatal", "err", err.Error())
		stop()
		os.Exit(1)
	}
}

// Require returns the value of each env var, or an error naming every missing one.
func Require(keys ...string) (map[string]string, error) {
	out := make(map[string]string, len(keys))
	var missing []string
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			out[k] = v
		} else {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required env: %v", missing)
	}
	return out, nil
}

// Getenv returns the env var or def when unset/empty.
func Getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// ParseFailRate validates PAYMENT_FAIL_RATE: a probability in [0,1].
func ParseFailRate(s string) (float64, error) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || f < 0 || f > 1 {
		return 0, fmt.Errorf("PAYMENT_FAIL_RATE must be a number in [0,1], got %q", s)
	}
	return f, nil
}

// ParseLatencyMS validates PAYMENT_LATENCY_MS: a non-negative integer.
func ParseLatencyMS(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("PAYMENT_LATENCY_MS must be a non-negative integer, got %q", s)
	}
	return n, nil
}

// Serve runs mux behind platform.Middleware plus GET /healthz and GET /metrics until ctx ends, then drains.
func Serve(ctx context.Context, addr string, mux *http.ServeMux) error {
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.Handle("GET /metrics", metrics.Handler())
	srv := &http.Server{Addr: addr, Handler: platform.Middleware(mux), ReadHeaderTimeout: 5 * time.Second}
	errCh := make(chan error, 1)
	go func() { errCh <- srv.ListenAndServe() }()
	slog.Info("service.listening", "addr", addr)
	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	}
}

func probe() int {
	addr := Getenv("HTTP_ADDR", ":8080")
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

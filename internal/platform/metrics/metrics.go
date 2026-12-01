// Package metrics owns the Prometheus collectors shared by every service and the
// GET /metrics handler. Collectors live on the default registry (Go runtime + process
// collectors come with it).
package metrics

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Service is the value of the `service` label. Entrypoints set it once at boot
// (svcrun.Exec, cmd/order); the monolith keeps the default.
var Service = "monolith"

var (
	HTTPRequests = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total", Help: "HTTP requests by service, method, mux route and status.",
	}, []string{"service", "method", "route", "status"})

	HTTPDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name: "http_request_duration_seconds", Help: "HTTP request latency by service, method and mux route.",
		Buckets: prometheus.DefBuckets,
	}, []string{"service", "method", "route"})

	OutboxUnpublished = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "outbox_unpublished", Help: "Outbox rows with published_at IS NULL.",
	}, []string{"service"})

	EventsProcessed = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "events_processed_total", Help: "Consumed events by type and result (ok|error|duplicate).",
	}, []string{"service", "type", "result"})

	// BreakerState: 0 closed, 1 half-open, 2 open.
	BreakerState = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "circuit_breaker_state", Help: "Circuit breaker state: 0 closed, 1 half-open, 2 open.",
	}, []string{"name"})
)

// Handler serves GET /metrics.
func Handler() http.Handler { return promhttp.Handler() }

// RefreshOutbox sets the outbox_unpublished gauge from the service's own pool.
func RefreshOutbox(ctx context.Context, pool *pgxpool.Pool) {
	qctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var n int64
	if err := pool.QueryRow(qctx, `SELECT count(*) FROM outbox WHERE published_at IS NULL`).Scan(&n); err != nil {
		if ctx.Err() == nil {
			slog.Warn("metrics.outbox.refresh_failed", "err", err.Error())
		}
		return
	}
	OutboxUnpublished.WithLabelValues(Service).Set(float64(n))
}

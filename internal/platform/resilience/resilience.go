// Package resilience is the single outbound-HTTP client for service-to-service calls:
// per-attempt timeout, retry with exponential backoff + jitter, and a circuit breaker.
package resilience

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/sony/gobreaker/v2"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"minipc-shop/internal/platform/metrics"
)

// ErrCircuitOpen means the breaker rejected the call without contacting the upstream.
var ErrCircuitOpen = errors.New("resilience: circuit open")

type Config struct {
	Name           string
	AttemptTimeout time.Duration // per attempt, default 2s
	MaxAttempts    int           // default 3
	BaseDelay      time.Duration // default 100ms, doubles per retry
	MaxDelay       time.Duration // default 1s
	Failures       int           // consecutive failures that open the breaker, default 5
	OpenTimeout    time.Duration // default 10s; then one half-open probe
	Transport      http.RoundTripper
}

type Client struct {
	cfg  Config
	http *http.Client
	cb   *gobreaker.CircuitBreaker[*http.Response]
}

func New(cfg Config) *Client {
	if cfg.AttemptTimeout <= 0 {
		cfg.AttemptTimeout = 2 * time.Second
	}
	if cfg.MaxAttempts <= 0 {
		cfg.MaxAttempts = 3
	}
	if cfg.BaseDelay <= 0 {
		cfg.BaseDelay = 100 * time.Millisecond
	}
	if cfg.MaxDelay <= 0 {
		cfg.MaxDelay = time.Second
	}
	if cfg.Failures <= 0 {
		cfg.Failures = 5
	}
	if cfg.OpenTimeout <= 0 {
		cfg.OpenTimeout = 10 * time.Second
	}
	if cfg.Transport == nil {
		cfg.Transport = http.DefaultTransport
	}
	metrics.BreakerState.WithLabelValues(cfg.Name).Set(0)
	c := &Client{
		cfg: cfg,
		// Client.Timeout (not a ctx deadline) so the caller can still read the body after Do returns.
		http: &http.Client{Timeout: cfg.AttemptTimeout, Transport: otelhttp.NewTransport(cfg.Transport)},
	}
	c.cb = gobreaker.NewCircuitBreaker[*http.Response](gobreaker.Settings{
		Name:        cfg.Name,
		MaxRequests: 1,
		Timeout:     cfg.OpenTimeout,
		ReadyToTrip: func(k gobreaker.Counts) bool { return k.ConsecutiveFailures >= uint32(cfg.Failures) },
		// A cancelled caller says nothing about upstream health.
		IsSuccessful: func(err error) bool { return err == nil || errors.Is(err, context.Canceled) },
		OnStateChange: func(name string, from, to gobreaker.State) {
			metrics.BreakerState.WithLabelValues(name).Set(stateValue(to))
			slog.Warn("circuit_breaker.state_change", "name", name, "from", from.String(), "to", to.String())
		},
	})
	return c
}

func stateValue(s gobreaker.State) float64 {
	switch s {
	case gobreaker.StateHalfOpen:
		return 1
	case gobreaker.StateOpen:
		return 2
	}
	return 0
}

// Do sends req (must have no body: GET/HEAD) and returns the first non-retryable response,
// including 4xx, which are the caller's to interpret and never retried. Network errors, 5xx
// and 429 are retried up to MaxAttempts; exhausting them counts as one breaker failure.
// The caller closes the returned body.
func (c *Client) Do(ctx context.Context, req *http.Request) (*http.Response, error) {
	resp, err := c.cb.Execute(func() (*http.Response, error) { return c.attempts(ctx, req) })
	if errors.Is(err, gobreaker.ErrOpenState) || errors.Is(err, gobreaker.ErrTooManyRequests) {
		return nil, fmt.Errorf("%w: %s", ErrCircuitOpen, c.cfg.Name)
	}
	return resp, err
}

func (c *Client) attempts(ctx context.Context, req *http.Request) (*http.Response, error) {
	var lastErr error
	for i := 0; i < c.cfg.MaxAttempts; i++ {
		if i > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(c.backoff(i)):
			}
		}
		resp, err := c.http.Do(req.Clone(ctx))
		switch {
		case err != nil:
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lastErr = err
		case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests:
			lastErr = fmt.Errorf("upstream status %d", resp.StatusCode)
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
			resp.Body.Close()
		default:
			return resp, nil
		}
		slog.Warn("resilience.attempt_failed", "name", c.cfg.Name, "attempt", i+1, "err", lastErr.Error())
	}
	return nil, fmt.Errorf("resilience: %s failed after %d attempts: %w", c.cfg.Name, c.cfg.MaxAttempts, lastErr)
}

// backoff is exponential with equal jitter: half fixed, half random in [0, d/2).
func (c *Client) backoff(retry int) time.Duration {
	d := c.cfg.BaseDelay << (retry - 1)
	if d <= 0 || d > c.cfg.MaxDelay {
		d = c.cfg.MaxDelay
	}
	return d/2 + time.Duration(rand.Int64N(int64(d/2)+1))
}

package resilience

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func newClient(name string) *Client {
	return New(Config{Name: name, BaseDelay: time.Millisecond, MaxDelay: 5 * time.Millisecond,
		Failures: 2, OpenTimeout: 50 * time.Millisecond, AttemptTimeout: time.Second})
}

func get(t *testing.T, c *Client, url string) (*http.Response, error) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, url, nil)
	return c.Do(context.Background(), req)
}

func TestRetryThenSuccess(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	resp, err := get(t, newClient("t-retry"), srv.URL)
	if err != nil || resp.StatusCode != 200 || n.Load() != 3 {
		t.Fatalf("err=%v calls=%d", err, n.Load())
	}
	resp.Body.Close()
}

func TestClientErrorNotRetried(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	resp, err := get(t, newClient("t-4xx"), srv.URL)
	if err != nil || resp.StatusCode != 404 || n.Load() != 1 {
		t.Fatalf("err=%v calls=%d", err, n.Load())
	}
	resp.Body.Close()
}

func TestBreakerOpensFastFailsAndRecovers(t *testing.T) {
	var n atomic.Int32
	var healthy atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		if healthy.Load() {
			return
		}
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := newClient("t-breaker")
	for i := 0; i < 2; i++ { // Failures=2 exhausted calls open the breaker
		if _, err := get(t, c, srv.URL); err == nil || errors.Is(err, ErrCircuitOpen) {
			t.Fatalf("call %d: want upstream error, got %v", i, err)
		}
	}
	before := n.Load()
	if _, err := get(t, c, srv.URL); !errors.Is(err, ErrCircuitOpen) || n.Load() != before {
		t.Fatalf("want fast-fail without calling upstream, err=%v calls %d->%d", err, before, n.Load())
	}
	time.Sleep(80 * time.Millisecond) // past OpenTimeout: next call is the half-open probe
	healthy.Store(true)
	resp, err := get(t, c, srv.URL)
	if err != nil {
		t.Fatalf("half-open probe: %v", err)
	}
	resp.Body.Close()
	resp, err = get(t, c, srv.URL) // closed again
	if err != nil {
		t.Fatalf("after recovery: %v", err)
	}
	resp.Body.Close()
}

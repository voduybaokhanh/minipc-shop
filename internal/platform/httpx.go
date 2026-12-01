package platform

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"minipc-shop/internal/platform/metrics"
	"minipc-shop/internal/platform/tracing"
)

// Every response uses one envelope so clients (and k6 checks) parse a single shape.
type envelope struct {
	Data  any        `json:"data,omitempty"`
	Error *errorBody `json:"error,omitempty"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Data: data})
}

// WriteError sends only a safe code+message; callers log the internal cause themselves.
func WriteError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(envelope{Error: &errorBody{Code: code, Message: message}})
}

// DecodeJSON rejects unknown fields and bodies over 1 MiB.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_body", "request body is not valid JSON for this endpoint")
		return false
	}
	return true
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// Unwrap lets http.ResponseController reach the real writer's Flush (SSE needs it).
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// observed reports whether a path is real traffic: probes and scrapes are not logged,
// counted or traced.
func observed(path string) bool { return path != "/healthz" && path != "/metrics" }

// Middleware is the one shared HTTP wrapper: tracing span, requestId, Prometheus metrics
// (labelled with the mux pattern, not the raw path) and one structured log line per request.
func Middleware(next http.Handler) http.Handler {
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get("X-Request-Id")
		if id == "" {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			id = hex.EncodeToString(b)
		}
		w.Header().Set("X-Request-Id", id)
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		start := time.Now()
		next.ServeHTTP(rec, r)
		if !observed(r.URL.Path) {
			return
		}
		elapsed := time.Since(start)
		// ServeMux sets r.Pattern on this same request; "GET /orders/{id}" -> "/orders/{id}".
		route := "unmatched"
		if _, p, ok := strings.Cut(r.Pattern, " "); ok {
			route = p
		} else if r.Pattern != "" {
			route = r.Pattern
		}
		metrics.HTTPRequests.WithLabelValues(metrics.Service, r.Method, route, strconv.Itoa(rec.status)).Inc()
		metrics.HTTPDuration.WithLabelValues(metrics.Service, r.Method, route).Observe(elapsed.Seconds())
		attrs := []any{"requestId", id, "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "durationMs", elapsed.Milliseconds()}
		if tid := tracing.TraceID(r.Context()); tid != "" {
			attrs = append(attrs, "traceId", tid)
		}
		slog.Info("http.request", attrs...)
	})
	return otelhttp.NewHandler(inner, "http",
		otelhttp.WithFilter(func(r *http.Request) bool { return observed(r.URL.Path) }),
		otelhttp.WithSpanNameFormatter(func(_ string, r *http.Request) string { return r.Method + " " + r.URL.Path }))
}

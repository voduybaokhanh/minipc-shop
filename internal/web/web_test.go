package web

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"minipc-shop/internal/platform"
	"minipc-shop/internal/platform/mq"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	ui := fstest.MapFS{"index.html": {Data: []byte("<html>idx</html>")}, "js/app.js": {Data: []byte("x")}}
	s := NewServer(Config{JWTSecret: secret, JWTIss: "demo", JaegerURL: "http://j", Static: ui}, NewHub())
	mux := http.NewServeMux()
	s.Register(mux)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {})
	ts := httptest.NewServer(platform.Middleware(mux)) // real middleware: Flush must survive it
	t.Cleanup(ts.Close)
	return s, ts
}

func TestJWT(t *testing.T) {
	_, ts := newTestServer(t)
	resp, err := http.Post(ts.URL+"/auth/demo-token", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Data struct{ Token, ExpiresAt string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(out.Data.Token, ".")
	if len(parts) != 3 {
		t.Fatalf("token parts = %d", len(parts))
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	if parts[2] != b64.EncodeToString(mac.Sum(nil)) {
		t.Fatal("bad signature")
	}
	hdr, _ := b64.DecodeString(parts[0])
	if string(hdr) != `{"alg":"HS256","typ":"JWT"}` {
		t.Fatalf("header %s", hdr)
	}
	raw, _ := b64.DecodeString(parts[1])
	var c struct {
		Iss, Sub string
		Exp      int64
	}
	_ = json.Unmarshal(raw, &c)
	if c.Iss != "demo" || c.Sub == "" {
		t.Fatalf("claims %+v", c)
	}
	if d := time.Until(time.Unix(c.Exp, 0)); d < 59*time.Minute || d > 61*time.Minute {
		t.Fatalf("exp in %s", d)
	}
	if _, err := time.Parse(time.RFC3339, out.Data.ExpiresAt); err != nil {
		t.Fatal(err)
	}
}

func TestSanitizeNoLeak(t *testing.T) {
	ev := mq.Event{ID: "e1", Type: mq.TypeOrderFailed, Traceparent: "00-abc123-def-01",
		Data: json.RawMessage(`{"orderId":"o1","customerId":"SECRET-CUST","reason":"no stock","items":[{"productId":"p","quantity":1}],"totalCents":999}`)}
	pe := Sanitize(ev, time.Unix(0, 0))
	b, _ := json.Marshal(pe)
	for _, bad := range []string{"SECRET-CUST", "customerId", "items", "999", "totalCents"} {
		if strings.Contains(string(b), bad) {
			t.Fatalf("leak %q in %s", bad, b)
		}
	}
	if pe.OrderID != "o1" || pe.TraceID != "abc123" || pe.Detail["reason"] != "no stock" || pe.At != "1970-01-01T00:00:00.000Z" {
		t.Fatalf("%+v", pe)
	}
	ok := Sanitize(mq.Event{Type: mq.TypePaymentSucceeded, Data: json.RawMessage(`{"orderId":"o","paymentId":"pay1"}`)}, time.Now())
	if ok.Detail["paymentId"] != "pay1" || ok.TraceID != "" {
		t.Fatalf("%+v", ok)
	}
	if c := Sanitize(mq.Event{Type: mq.TypeOrderCreated, Data: json.RawMessage(`{"orderId":"o","customerId":"c"}`)}, time.Now()); len(c.Detail) != 0 {
		t.Fatalf("%+v", c.Detail)
	}
}

func TestRingCap(t *testing.T) {
	h := NewHub()
	for i := 0; i < ringSize+50; i++ {
		h.Publish(PublicEvent{ID: fmt.Sprint(i), OrderID: "o"})
	}
	if len(h.ring) != ringSize || h.ring[0].ID != "50" {
		t.Fatalf("len=%d first=%s", len(h.ring), h.ring[0].ID)
	}
	if got := h.ByOrder("o", maxOrderEvents); len(got) != maxOrderEvents || got[len(got)-1].ID != fmt.Sprint(ringSize+49) {
		t.Fatalf("ByOrder len=%d", len(got))
	}
}

func TestEventsEndpoint(t *testing.T) {
	s, ts := newTestServer(t)
	s.hub.Publish(PublicEvent{ID: "1", OrderID: "a"})
	s.hub.Publish(PublicEvent{ID: "2", OrderID: "b"})
	s.hub.Publish(PublicEvent{ID: "3", OrderID: "a"})
	if r, _ := http.Get(ts.URL + "/events"); r.StatusCode != 400 {
		t.Fatalf("status %d", r.StatusCode)
	}
	r, _ := http.Get(ts.URL + "/events?orderId=a")
	var out struct{ Data []PublicEvent }
	_ = json.NewDecoder(r.Body).Decode(&out)
	if len(out.Data) != 2 || out.Data[0].ID != "1" {
		t.Fatalf("%+v", out.Data)
	}
}

func TestSSEReplayAndLive(t *testing.T) {
	s, ts := newTestServer(t)
	for i := 0; i < 60; i++ {
		s.hub.Publish(PublicEvent{ID: fmt.Sprint(i)})
	}
	resp, err := http.Get(ts.URL + "/events/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.Header.Get("X-Accel-Buffering") != "no" || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("headers %v", resp.Header)
	}
	sc := bufio.NewScanner(resp.Body)
	var ids []string
	for len(ids) < 50 && sc.Scan() {
		if v, ok := strings.CutPrefix(sc.Text(), "id: "); ok {
			ids = append(ids, v)
		}
	}
	if len(ids) != 50 || ids[0] != "10" || ids[49] != "59" {
		t.Fatalf("replay %v", ids)
	}
	s.hub.Publish(PublicEvent{ID: "live"})
	for sc.Scan() {
		if sc.Text() == "id: live" {
			return
		}
	}
	t.Fatal("live event not received")
}

func TestSSEPing(t *testing.T) {
	s, ts := newTestServer(t)
	s.ping = 20 * time.Millisecond
	resp, err := http.Get(ts.URL + "/events/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		if sc.Text() == ": ping" {
			return
		}
	}
	t.Fatal("no ping")
}

func TestSlowClientDropped(t *testing.T) {
	h := NewHub()
	_, ch := h.Subscribe(0)
	for i := 0; i < subBuffer+1; i++ {
		h.Publish(PublicEvent{ID: "x"})
	}
	n := 0
	for range ch { // must terminate: channel closed by hub
		n++
	}
	if n != subBuffer {
		t.Fatalf("buffered %d", n)
	}
	if len(h.subs) != 0 {
		t.Fatal("slow subscriber not removed")
	}
	h.Unsubscribe(ch) // no double-close panic
}

func TestStaticAndFallback(t *testing.T) {
	_, ts := newTestServer(t)
	get := func(p string) (int, string, http.Header) {
		r, err := http.Get(ts.URL + p)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		var sb strings.Builder
		_, _ = bufio.NewReader(r.Body).WriteTo(&sb)
		return r.StatusCode, sb.String(), r.Header
	}
	if c, b, h := get("/"); c != 200 || !strings.Contains(b, "idx") || h.Get("Cache-Control") != "no-cache" ||
		h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("/ %d %q %v", c, b, h)
	}
	if c, b, _ := get("/some/spa/route"); c != 200 || !strings.Contains(b, "idx") {
		t.Fatalf("fallback %d %q", c, b)
	}
	if c, b, h := get("/js/app.js"); c != 200 || b != "x" || h.Get("Cache-Control") != "no-cache" || h.Get("ETag") == "" {
		t.Fatalf("asset %d %q %v", c, b, h)
	}
	// A missing file with an extension must be a real 404, not index.html.
	if c, b, _ := get("/js/missing.js"); c != 404 || strings.Contains(b, "idx") {
		t.Fatalf("missing asset %d %q", c, b)
	}
	for _, p := range []string{"/products", "/orders/1", "/inventory", "/notifications", "/ai/x", "/auth/other", "/events/bogus", "/config/x"} {
		if c, _, _ := get(p); c != 404 {
			t.Fatalf("%s -> %d, want 404", p, c)
		}
	}
	if c, b, _ := get("/config"); c != 200 || !strings.Contains(b, `"jaegerUrl":"http://j"`) {
		t.Fatalf("config %d %q", c, b)
	}
}

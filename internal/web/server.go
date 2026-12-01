package web

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"minipc-shop/internal/platform"
)

const (
	replayOnConnect = 50
	maxOrderEvents  = 200
	pingEvery       = 15 * time.Second
)

// Config is the runtime wiring of the web service.
type Config struct {
	JWTSecret []byte
	JWTIss    string
	JaegerURL string
	Static    fs.FS // root of the UI files (index.html at top level)
}

type Server struct {
	cfg  Config
	hub  *Hub
	now  func() time.Time
	ping time.Duration
}

func NewServer(cfg Config, hub *Hub) *Server {
	return &Server{cfg: cfg, hub: hub, now: time.Now, ping: pingEvery}
}

// apiPrefixes belong to other services behind the gateway; if they ever reach here they must
// 404 instead of falling back to the SPA shell.
var apiPrefixes = []string{"auth", "events", "config", "healthz", "metrics", "products", "orders", "inventory", "notifications", "ai"}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /auth/demo-token", s.demoToken)
	mux.HandleFunc("GET /config", s.config)
	mux.HandleFunc("GET /events", s.events)
	mux.HandleFunc("GET /events/stream", s.stream)
	mux.HandleFunc("GET /{path...}", s.static)
}

func (s *Server) demoToken(w http.ResponseWriter, _ *http.Request) {
	tok, exp, err := MintToken(s.cfg.JWTSecret, s.cfg.JWTIss, s.now())
	if err != nil {
		slog.Error("web.mint_failed", "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "could not issue token")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	platform.WriteJSON(w, http.StatusOK, map[string]any{"token": tok, "expiresAt": exp.Format(time.RFC3339)})
}

func (s *Server) config(w http.ResponseWriter, _ *http.Request) {
	platform.WriteJSON(w, http.StatusOK, map[string]string{"jaegerUrl": s.cfg.JaegerURL})
}

func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("orderId")
	if id == "" {
		platform.WriteError(w, http.StatusBadRequest, "invalid_request", "orderId query parameter is required")
		return
	}
	platform.WriteJSON(w, http.StatusOK, s.hub.ByOrder(id, maxOrderEvents))
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if err := rc.Flush(); err != nil {
		slog.Error("web.sse_no_flush", "err", err.Error())
		return
	}
	replay, ch := s.hub.Subscribe(replayOnConnect)
	defer s.hub.Unsubscribe(ch)
	send := func(ev PublicEvent) bool {
		b, _ := json.Marshal(ev)
		if _, err := fmt.Fprintf(w, "id: %s\ndata: %s\n\n", ev.ID, b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	for _, ev := range replay {
		if !send(ev) {
			return
		}
	}
	tick := time.NewTicker(s.ping)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok { // hub dropped us as a slow client
				return
			}
			if !send(ev) {
				return
			}
		case <-tick.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
				return
			}
		}
	}
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	p := path.Clean("/" + r.PathValue("path"))
	first, _, _ := strings.Cut(strings.TrimPrefix(p, "/"), "/")
	for _, pre := range apiPrefixes {
		if first == pre {
			platform.WriteError(w, http.StatusNotFound, "not_found", "no such route")
			return
		}
	}
	h := w.Header()
	h.Set("Content-Security-Policy", "default-src 'self'; connect-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; frame-ancestors 'none'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")

	name := strings.TrimPrefix(p, "/")
	if name == "" || name == "index.html" {
		name = "index.html"
	} else if st, err := fs.Stat(s.cfg.Static, name); err != nil || st.IsDir() {
		// A missing file with an extension is a broken asset reference, not an SPA route:
		// answering it with index.html would hide the error behind a 200 HTML page.
		if path.Ext(name) != "" {
			platform.WriteError(w, http.StatusNotFound, "not_found", "no such file")
			return
		}
		name = "index.html" // SPA fallback
	}
	body, err := fs.ReadFile(s.cfg.Static, name)
	if err != nil {
		slog.Error("web.static_read", "name", name, "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "UI asset unavailable")
		return
	}
	// Always revalidate: the files are unversioned, so a time-based max-age would keep serving
	// a stale UI after a redeploy. The content-hash ETag turns each revalidation into a 304.
	sum := sha256.Sum256(body)
	h.Set("ETag", `"`+hex.EncodeToString(sum[:8])+`"`)
	h.Set("Cache-Control", "no-cache")
	http.ServeContent(w, r, name, time.Time{}, strings.NewReader(string(body)))
}

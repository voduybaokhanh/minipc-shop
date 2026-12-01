package catalog

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"

	"minipc-shop/internal/platform"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

func (m *Module) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /products", m.handleList)
	mux.HandleFunc("GET /products/{id}", m.handleGet)
}

// parsePage applies defaults, clamps limit to maxLimit, and rejects non-numeric or negative input.
func parsePage(q url.Values) (limit, offset int, err error) {
	limit, offset = defaultLimit, 0
	if v := q.Get("limit"); v != "" {
		if limit, err = strconv.Atoi(v); err != nil || limit < 1 {
			return 0, 0, fmt.Errorf("limit must be a positive integer")
		}
		limit = min(limit, maxLimit)
	}
	if v := q.Get("offset"); v != "" {
		if offset, err = strconv.Atoi(v); err != nil || offset < 0 {
			return 0, 0, fmt.Errorf("offset must be a non-negative integer")
		}
	}
	return limit, offset, nil
}

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := parsePage(r.URL.Query())
	if err != nil {
		platform.WriteError(w, http.StatusBadRequest, "invalid_query", err.Error())
		return
	}
	ps, err := m.List(r.Context(), limit, offset)
	if err != nil {
		slog.Error("catalog.list", "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	platform.WriteJSON(w, http.StatusOK, ps)
}

func (m *Module) handleGet(w http.ResponseWriter, r *http.Request) {
	p, err := m.Get(r.Context(), r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		platform.WriteError(w, http.StatusNotFound, "product_not_found", "product not found")
		return
	}
	if err != nil {
		slog.Error("catalog.get", "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	platform.WriteJSON(w, http.StatusOK, p)
}

package ordersvc

import (
	"errors"
	"log/slog"
	"net/http"

	"minipc-shop/internal/platform"
)

func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders", s.handleCreate)
	mux.HandleFunc("GET /orders/{id}", s.handleGet)
}

func (s *Service) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if !platform.DecodeJSON(w, r, &in) {
		return
	}
	o, created, err := s.Create(r.Context(), in)
	if err != nil {
		writeErr(w, r, err)
		return
	}
	status := http.StatusOK // replay of an existing order
	if created {
		status = http.StatusAccepted
	}
	platform.WriteJSON(w, status, o)
}

func (s *Service) handleGet(w http.ResponseWriter, r *http.Request) {
	o, err := s.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, r, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, o)
}

func writeErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		platform.WriteError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrNotFound):
		platform.WriteError(w, http.StatusNotFound, "not_found", "order not found")
	case errors.Is(err, ErrUnavailable):
		platform.WriteError(w, http.StatusBadGateway, "upstream_unavailable", "catalog is unavailable")
	default:
		slog.Error("order.internal", "requestId", w.Header().Get("X-Request-Id"), "path", r.URL.Path, "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

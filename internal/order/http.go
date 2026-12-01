package order

import (
	"errors"
	"log/slog"
	"net/http"

	"minipc-shop/internal/platform"
)

func (m *Module) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /orders", m.handleCreate)
	mux.HandleFunc("GET /orders/{id}", m.handleGet)
}

func (m *Module) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in CreateInput
	if !platform.DecodeJSON(w, r, &in) {
		return
	}
	o, err := m.Create(r.Context(), in)
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, o)
}

func (m *Module) handleGet(w http.ResponseWriter, r *http.Request) {
	o, err := m.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, o)
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		platform.WriteError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, ErrNotFound):
		platform.WriteError(w, http.StatusNotFound, "not_found", "order not found")
	case errors.Is(err, ErrOutOfStock):
		platform.WriteError(w, http.StatusConflict, "out_of_stock", "one or more items are out of stock")
	case errors.Is(err, ErrPaymentFailed):
		platform.WriteError(w, http.StatusPaymentRequired, "payment_failed", "payment was declined")
	default:
		slog.Error("order.internal", "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

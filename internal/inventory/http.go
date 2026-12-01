package inventory

import (
	"errors"
	"log/slog"
	"net/http"

	"minipc-shop/internal/platform"
)

func (m *Module) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /inventory/{productId}", m.handleAvailable)
}

func (m *Module) handleAvailable(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("productId")
	q, err := m.Available(r.Context(), id)
	if errors.Is(err, ErrUnknownProduct) {
		platform.WriteError(w, http.StatusNotFound, "product_not_found", "product not found")
		return
	}
	if err != nil {
		slog.Error("inventory.available", "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	platform.WriteJSON(w, http.StatusOK, Item{ProductID: id, Quantity: q})
}

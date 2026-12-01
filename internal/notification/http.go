package notification

import (
	"log/slog"
	"net/http"

	"minipc-shop/internal/platform"
)

func (m *Module) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /notifications", m.handleList)
}

func (m *Module) handleList(w http.ResponseWriter, r *http.Request) {
	orderID := r.URL.Query().Get("orderId")
	if orderID == "" {
		platform.WriteError(w, http.StatusBadRequest, "invalid_query", "orderId is required")
		return
	}
	msgs, err := m.listByOrder(r.Context(), orderID)
	if err != nil {
		slog.Error("notification.list", "err", err.Error())
		platform.WriteError(w, http.StatusInternalServerError, "internal", "internal error")
		return
	}
	platform.WriteJSON(w, http.StatusOK, msgs)
}

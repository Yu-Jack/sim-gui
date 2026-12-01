package update

import (
	"encoding/json"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/core"
	"net/http"

	"github.com/Yu-Jack/sim-gui/pkg/updater"
)

type Handler struct {
	*core.Deps
}

func NewHandler(deps *core.Deps) *Handler {
	return &Handler{Deps: deps}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/update-status", h.handleGetUpdateStatus)
}

func (h *Handler) handleGetUpdateStatus(w http.ResponseWriter, r *http.Request) {
	// If updater is not initialized, return disabled status
	if h.Updater == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(updater.UpdateStatus{
			UpdateAvailable: false,
			Message:         "Update checking is disabled",
		})
		return
	}

	status := h.Updater.GetStatus()
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

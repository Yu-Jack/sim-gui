package migration

import (
	"encoding/json"
	"net/http"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

type Handler struct {
	*service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{Service: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/workspaces/{name}/vm-pods", h.handleGetVMPods)
	mux.HandleFunc("POST /api/workspaces/{name}/live-migration-check", h.handleCheckLiveMigration)
}

func (h *Handler) handleCheckLiveMigration(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		VersionID string `json:"versionID"`
		Namespace string `json:"namespace"`
		PodName   string `json:"podName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.VersionID == "" || req.Namespace == "" || req.PodName == "" {
		http.Error(w, "versionID, namespace and podName are required", http.StatusBadRequest)
		return
	}

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Check if version exists
	if !service.HasVersionInWorkspace(ws, req.VersionID) {
		http.Error(w, "Version not found", http.StatusNotFound)
		return
	}

	result := h.CheckLiveMigration(r.Context(), name, req.VersionID, req.Namespace, req.PodName)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

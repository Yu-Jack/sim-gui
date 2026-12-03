package migration

import (
	"encoding/json"
	"net/http"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

func (h *Handler) handleGetVMPods(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		VersionID string `json:"versionID"`
		Namespace string `json:"namespace"`
		VMName    string `json:"vmName"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if req.VersionID == "" || req.Namespace == "" || req.VMName == "" {
		http.Error(w, "versionID, namespace and vmName are required", http.StatusBadRequest)
		return
	}
	if err := utils.ValidateK8sName("namespace", req.Namespace); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := utils.ValidateK8sName("vmName", req.VMName); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	if !service.HasVersionInWorkspace(ws, req.VersionID) {
		http.Error(w, "Version not found", http.StatusNotFound)
		return
	}

	result := h.GetVMPods(r.Context(), name, req.VersionID, req.Namespace, req.VMName)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(result)
}

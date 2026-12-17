package workspace

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sharestore "github.com/Yu-Jack/sim-gui/pkg/server/sharing"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

type Handler struct {
	*service.Service
	shares sharestore.Store
}

func NewHandler(svc *service.Service, stores ...sharestore.Store) *Handler {
	handler := &Handler{Service: svc}
	if len(stores) > 0 {
		handler.shares = stores[0]
	}
	return handler
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces", h.handleListWorkspaces)
	mux.HandleFunc("POST /api/workspaces", h.handleCreateWorkspace)
	mux.HandleFunc("POST /api/workspaces/import", h.handleImportBundles)
	mux.HandleFunc("POST /api/workspaces/import/upload", h.handleImportUpload)
	mux.HandleFunc("GET /api/workspaces/{name}", h.handleGetWorkspace)
	mux.HandleFunc("DELETE /api/workspaces/{name}", h.handleDeleteWorkspace)
	mux.HandleFunc("PUT /api/workspaces/{name}", h.handleRenameWorkspace)
	mux.HandleFunc("POST /api/workspaces/{name}/clean-all", h.handleCleanAllWorkspaceImages)
	mux.HandleFunc("POST /api/clean-all", h.handleCleanAllImages)
	mux.HandleFunc("POST /api/workspaces/{name}/resource-history", h.handleGetResourceHistory)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/resource-yaml", h.handleGetResourceYAML)
	mux.HandleFunc("GET /api/workspaces/{name}/namespaces", h.handleGetNamespaces)
	mux.HandleFunc("GET /api/workspaces/{name}/resource-types", h.handleGetResourceTypes)
	mux.HandleFunc("GET /api/workspaces/{name}/resources", h.handleGetResources)
}

func (h *Handler) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	workspaces, err := h.ListWorkspaces()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(workspaces)
}

func (h *Handler) handleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if err := utils.ValidateWorkspaceName(req.Name); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ws := model.Workspace{
		Name:        req.Name,
		DisplayName: req.Name,
		CreatedAt:   time.Now(),
		Versions:    []model.Version{},
	}

	if err := h.Store.CreateWorkspace(ws); err != nil {
		if os.IsExist(err) {
			http.Error(w, "Workspace already exists", http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(ws)
}

func (h *Handler) handleImportBundles(w http.ResponseWriter, r *http.Request) {
	var req service.ImportBundlesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	result, err := h.ImportBundles(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if result.CreatedWorkspace {
		w.WriteHeader(http.StatusCreated)
	} else {
		w.WriteHeader(http.StatusOK)
	}
	json.NewEncoder(w).Encode(result)
}

func (h *Handler) handleRenameWorkspace(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	newDisplayName := req.Name
	if strings.TrimSpace(newDisplayName) == "" {
		http.Error(w, "New workspace name cannot be empty", http.StatusBadRequest)
		return
	}

	if err := h.Store.MutateWorkspace(name, func(ws *model.Workspace) error {
		ws.DisplayName = newDisplayName
		return nil
	}); err != nil {
		if os.IsNotExist(err) {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	ws, err := h.WorkspaceView(r.Context(), name)
	if err != nil {
		status := http.StatusInternalServerError
		if os.IsNotExist(err) {
			status = http.StatusNotFound
		}
		http.Error(w, err.Error(), status)
		return
	}
	json.NewEncoder(w).Encode(ws)
}

func (h *Handler) handleCleanAllWorkspaceImages(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	unlock, err := h.LockWorkspace(r.Context(), name)
	if err != nil {
		http.Error(w, "workspace lock unavailable", http.StatusServiceUnavailable)
		return
	}
	defer unlock()

	// Get workspace to iterate through versions
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to get workspace: %v", err), http.StatusInternalServerError)
		return
	}

	// Clean all versions and collect results
	if err := h.InvalidateWorkspaceCache(name); err != nil {
		http.Error(w, "executor cache coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	var results []service.CleanVersionResult
	for _, version := range ws.Versions {
		if version.Type == model.VersionTypeRuntime {
			continue
		}
		instanceName := h.InstanceName(name, version.ID)
		err := h.Runtime.Clean(r.Context(), instanceName)
		if err == nil {
			// Reset ready state after successful clean
			err = h.ResetVersionReadyState(name, version.ID)
		}
		results = append(results, service.CleanVersionResult{
			VersionID: version.ID,
			Error:     err,
		})
	}

	errors := service.FormatCleanResults(results)

	if len(errors) > 0 {
		http.Error(w, fmt.Sprintf("Some operations failed: %v", strings.Join(errors, "; ")), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleCleanAllImages(w http.ResponseWriter, r *http.Request) {
	// Get all workspaces
	workspaces, err := h.Store.ListWorkspaces()
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to list workspaces: %v", err), http.StatusInternalServerError)
		return
	}

	// Clean all versions across all workspaces
	if err := h.ClearExecCache(); err != nil {
		http.Error(w, "executor cache coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	var results []service.CleanVersionResult
	for _, ws := range workspaces {
		unlock, err := h.LockWorkspace(r.Context(), ws.Name)
		if err != nil {
			results = append(results, service.CleanVersionResult{VersionID: ws.Name, Error: err})
			continue
		}
		current, err := h.Store.GetWorkspace(ws.Name)
		if err != nil {
			results = append(results, service.CleanVersionResult{VersionID: ws.Name, Error: err})
			unlock()
			continue
		}
		for _, version := range current.Versions {
			if version.Type == model.VersionTypeRuntime {
				continue
			}
			instanceName := h.InstanceName(ws.Name, version.ID)
			err := h.Runtime.Clean(r.Context(), instanceName)
			if err == nil {
				// Reset ready state after successful clean
				err = h.ResetVersionReadyState(ws.Name, version.ID)
			}
			results = append(results, service.CleanVersionResult{
				VersionID: fmt.Sprintf("%s/%s", ws.Name, version.ID),
				Error:     err,
			})
		}
		unlock()
	}

	errors := service.FormatCleanResults(results)

	if len(errors) > 0 {
		http.Error(w, fmt.Sprintf("Some operations failed: %v", strings.Join(errors, "; ")), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	unlock, err := h.LockWorkspace(r.Context(), name)
	if err != nil {
		http.Error(w, "workspace lock unavailable", http.StatusServiceUnavailable)
		return
	}
	defer unlock()
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if err := h.InvalidateWorkspaceCache(name); err != nil {
		http.Error(w, "executor cache coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	if h.shares != nil {
		if err := h.shares.RevokeWorkspace(h.UserKey, name); err != nil {
			http.Error(w, "Failed to revoke workspace sharing", http.StatusInternalServerError)
			return
		}
	}

	// Cleanup all versions
	for _, v := range ws.Versions {
		instanceName := h.InstanceName(name, v.ID)

		if v.Type != model.VersionTypeRuntime {
			if err := h.Runtime.Clean(r.Context(), instanceName); err != nil {
				http.Error(w, fmt.Sprintf("Failed to clean simulator %s: %v", instanceName, err), http.StatusInternalServerError)
				return
			}
		}

		// Cleanup code-server directory
		if err := h.RemoveCodeServerDirectory(r.Context(), name, v.ID); err != nil {
			if h.Kubernetes != nil {
				http.Error(w, fmt.Sprintf("Failed to cleanup code-server directory: %v", err), http.StatusInternalServerError)
				return
			}
			fmt.Printf("Failed to cleanup code-server directory: %v\n", err)
		}
	}

	// Remove workspace directory
	workspacePath := fmt.Sprintf("%s/workspaces/%s", h.DataDir, name)
	if err := os.RemoveAll(workspacePath); err != nil {
		http.Error(w, fmt.Sprintf("Failed to remove workspace files: %v", err), http.StatusInternalServerError)
		return
	}

	// Delete from store
	if err := h.Store.DeleteWorkspace(name); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

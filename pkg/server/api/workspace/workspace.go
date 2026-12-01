package workspace

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/core"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

type Handler struct {
	*core.Deps
}

func NewHandler(deps *core.Deps) *Handler {
	return &Handler{Deps: deps}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces", h.handleListWorkspaces)
	mux.HandleFunc("POST /api/workspaces", h.handleCreateWorkspace)
	mux.HandleFunc("GET /api/workspaces/{name}", h.handleGetWorkspace)
	mux.HandleFunc("DELETE /api/workspaces/{name}", h.handleDeleteWorkspace)
	mux.HandleFunc("PUT /api/workspaces/{name}", h.handleRenameWorkspace)
	mux.HandleFunc("POST /api/workspaces/{name}/clean-all", h.handleCleanAllWorkspaceImages)
	mux.HandleFunc("POST /api/clean-all", h.handleCleanAllImages)
	mux.HandleFunc("POST /api/workspaces/{name}/resource-history", h.handleGetResourceHistory)
	mux.HandleFunc("GET /api/workspaces/{name}/namespaces", h.handleGetNamespaces)
	mux.HandleFunc("GET /api/workspaces/{name}/resource-types", h.handleGetResourceTypes)
	mux.HandleFunc("GET /api/workspaces/{name}/resources", h.handleGetResources)
}

func (h *Handler) handleListWorkspaces(w http.ResponseWriter, r *http.Request) {
	workspaces, err := h.Store.ListWorkspaces()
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

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	ws.DisplayName = newDisplayName
	if err := h.Store.UpdateWorkspace(*ws); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleGetWorkspace(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	json.NewEncoder(w).Encode(ws)
}

func (h *Handler) handleCleanAllWorkspaceImages(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	// Get workspace to iterate through versions
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to get workspace: %v", err), http.StatusInternalServerError)
		return
	}

	// Clean all versions and collect results
	h.InvalidateWorkspaceCache(name)
	var results []core.CleanVersionResult
	for _, version := range ws.Versions {
		instanceName := fmt.Sprintf("%s-%s", name, version.ID)
		err := h.Cleaner.CleanInstance(instanceName)
		if err == nil {
			// Reset ready state after successful clean
			err = h.ResetVersionReadyState(name, version.ID)
		}
		results = append(results, core.CleanVersionResult{
			VersionID: version.ID,
			Error:     err,
		})
	}

	errors := core.FormatCleanResults(results)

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
	h.ClearExecCache()
	var results []core.CleanVersionResult
	for _, ws := range workspaces {
		for _, version := range ws.Versions {
			instanceName := fmt.Sprintf("%s-%s", ws.Name, version.ID)
			err := h.Cleaner.CleanInstance(instanceName)
			if err == nil {
				// Reset ready state after successful clean
				err = h.ResetVersionReadyState(ws.Name, version.ID)
			}
			results = append(results, core.CleanVersionResult{
				VersionID: fmt.Sprintf("%s/%s", ws.Name, version.ID),
				Error:     err,
			})
		}
	}

	errors := core.FormatCleanResults(results)

	if len(errors) > 0 {
		http.Error(w, fmt.Sprintf("Some operations failed: %v", strings.Join(errors, "; ")), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

type ResourceVersionResult struct {
	VersionID string `json:"versionID"`
	Content   string `json:"content"`
	Error     string `json:"error,omitempty"`
	Status    string `json:"status"` // "found", "not_found", "stopped", "error"
}

func (h *Handler) CollectResourceHistory(name, resource string) ([]ResourceVersionResult, error) {
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		return nil, err
	}

	var results []ResourceVersionResult

	for _, v := range ws.Versions {
		if v.Type != model.VersionTypeRuntime {
			instanceName := fmt.Sprintf("%s-%s", name, v.ID)
			containers, err := h.Docker.FindRunningContainer(instanceName)
			if err != nil || len(containers) == 0 {
				results = append(results, ResourceVersionResult{
					VersionID: v.ID,
					Status:    "stopped",
					Error:     "Container not running",
				})
				continue
			}
		}

		exec, err := h.GetExecutor(name, v.ID)
		if err != nil {
			results = append(results, ResourceVersionResult{
				VersionID: v.ID,
				Status:    "error",
				Error:     err.Error(),
			})
			continue
		}

		// Execute kubectl get <resource> -o yaml
		// Support format: namespace/type/name or type/name
		parts := strings.Split(resource, "/")
		var args []string
		if len(parts) == 3 {
			namespace := parts[0]
			resourceType := parts[1]
			resourceName := parts[2]
			if err := utils.ValidateK8sName("namespace", namespace); err != nil {
				return nil, err
			}
			if err := utils.ValidateK8sName("resourceType", resourceType); err != nil {
				return nil, err
			}
			if err := utils.ValidateK8sName("resourceName", resourceName); err != nil {
				return nil, err
			}
			args = []string{"get", "-n", namespace, "-o", "yaml", "--", resourceType, resourceName}
		} else if len(parts) == 2 {
			resourceType := parts[0]
			resourceName := parts[1]
			if err := utils.ValidateK8sName("resourceType", resourceType); err != nil {
				return nil, err
			}
			if err := utils.ValidateK8sName("resourceName", resourceName); err != nil {
				return nil, err
			}
			args = []string{"get", "-o", "yaml", "--", resourceType, resourceName}
		} else {
			return nil, fmt.Errorf("invalid resource format %q: expected type/name or namespace/type/name", resource)
		}

		stdout, stderr, err := utils.ExecKubectl(exec, args...)

		if err != nil {
			results = append(results, ResourceVersionResult{
				VersionID: v.ID,
				Status:    "error",
				Error:     err.Error(),
			})
			continue
		}

		if stderr != "" {
			results = append(results, ResourceVersionResult{
				VersionID: v.ID,
				Status:    "not_found",
				Error:     stderr,
			})
			continue
		}

		results = append(results, ResourceVersionResult{
			VersionID: v.ID,
			Status:    "found",
			Content:   stdout,
		})
	}

	return results, nil
}

func (h *Handler) handleGetResourceHistory(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Resource string `json:"resource"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	results, err := h.CollectResourceHistory(name, req.Resource)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(results)
}

func (h *Handler) handleGetNamespaces(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.URL.Query().Get("version")
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var exec executor.Executor
	if versionID != "" {
		var err error
		exec, err = h.GetExecutor(name, versionID)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
	} else {
		var err error
		exec, err = utils.FindLatestAvailableExecutor(name, ws, h.Docker)
		if err != nil {
			http.Error(w, err.Error(), http.StatusNotFound)
			return
		}
	}

	stdout, _, err := utils.ExecKubectl(exec, "get", "namespaces", "-o", "jsonpath={.items[*].metadata.name}")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	namespaces := strings.Split(strings.TrimSpace(stdout), " ")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(namespaces)
}

func (h *Handler) handleGetResourceTypes(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	exec, err := utils.FindLatestAvailableExecutor(name, ws, h.Docker)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	stdout, _, err := utils.ExecKubectl(exec, "api-resources", "--verbs=list", "-o", "name")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	resources := strings.Split(strings.TrimSpace(stdout), "\n")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resources)
}

func (h *Handler) handleGetResources(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	namespace := r.URL.Query().Get("namespace")
	resourceType := r.URL.Query().Get("resourceType")
	keyword := r.URL.Query().Get("keyword")
	versionID := r.URL.Query().Get("version")

	if namespace == "" || resourceType == "" {
		http.Error(w, "namespace and resourceType are required", http.StatusBadRequest)
		return
	}
	if err := utils.ValidateK8sName("namespace", namespace); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := utils.ValidateK8sName("resourceType", resourceType); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	resourceMap := make(map[string]bool)

	for _, v := range ws.Versions {
		if versionID != "" && v.ID != versionID {
			continue
		}

		if v.Type != model.VersionTypeRuntime {
			instanceName := fmt.Sprintf("%s-%s", name, v.ID)
			containers, err := h.Docker.FindRunningContainer(instanceName)
			if err != nil || len(containers) == 0 {
				continue
			}
		}

		exec, err := h.GetExecutor(name, v.ID)
		if err != nil {
			continue
		}

		stdout, _, err := utils.ExecKubectl(exec, "get", resourceType, "-n", namespace, "-o", "jsonpath={.items[*].metadata.name}")
		if err != nil {
			continue
		}

		resources := strings.Split(strings.TrimSpace(stdout), " ")
		for _, res := range resources {
			if res != "" {
				resourceMap[res] = true
			}
		}
	}

	filtered := make([]string, 0)
	for res := range resourceMap {
		if keyword == "" || strings.Contains(res, keyword) {
			filtered = append(filtered, res)
		}
	}
	sort.Strings(filtered)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(filtered)
}

func (h *Handler) handleDeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Cleanup all versions
	h.InvalidateWorkspaceCache(name)
	for _, v := range ws.Versions {
		instanceName := fmt.Sprintf("%s-%s", name, v.ID)

		// Remove container
		if err := h.Docker.RemoveContainer(instanceName); err != nil {
			fmt.Printf("Failed to remove container %s: %v\n", instanceName, err)
		}

		// Remove images
		_ = h.Docker.RemoveImages(instanceName)

		// Cleanup code-server directory
		codeServerContainer := "sim-cli-code-server"
		targetDir := fmt.Sprintf("/home/coder/project/%s-%s", name, v.ID)
		if _, _, err := h.Docker.ExecContainer(codeServerContainer, []string{"rm", "-rf", targetDir}, nil); err != nil {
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

package version

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/core"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/kubeconfig"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/clientcmd/api"
)

type Handler struct {
	*core.Deps
}

func NewHandler(deps *core.Deps) *Handler {
	return &Handler{Deps: deps}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces/{name}/kubeconfig", h.handleExportWorkspaceKubeconfig)
	mux.HandleFunc("POST /api/workspaces/{name}/versions", h.handleUploadVersion)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/start", h.handleStartSimulator)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/stop", h.handleStopSimulator)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/status", h.handleGetSimulatorStatus)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/kubeconfig", h.handleGetKubeconfig)
	mux.HandleFunc("DELETE /api/workspaces/{name}/versions/{versionID}", h.handleDeleteVersion)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/clean-image", h.handleCleanVersionImage)
}

func (h *Handler) handleUploadVersion(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Parse multipart form
	if err := r.ParseMultipartForm(100 << 20); err != nil { // 100 MB max memory
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		http.Error(w, "No file uploaded", http.StatusBadRequest)
		return
	}

	versionID := getNextVersionID(ws)
	versionPath := filepath.Join(h.DataDir, "workspaces", name, versionID)

	if err := os.MkdirAll(versionPath, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var version *model.Version

	if isKubeconfigFile(files) {
		version, err = processKubeconfigUpload(files, versionPath, versionID)
	} else {
		version, err = processSupportBundleUpload(files, versionPath, versionID)
	}

	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	ws.Versions = append(ws.Versions, *version)
	if err := h.Store.UpdateWorkspace(*ws); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleStartSimulator(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var version *model.Version
	for _, v := range ws.Versions {
		if v.ID == versionID {
			version = &v
			break
		}
	}

	if version == nil {
		http.Error(w, "Version not found", http.StatusNotFound)
		return
	}

	if version.Type == model.VersionTypeRuntime {
		w.WriteHeader(http.StatusOK)
		return
	}

	instanceName := fmt.Sprintf("%s-%s", name, versionID)

	// Check if exists (running or stopped)
	containers, err := h.Docker.FindContainer(instanceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if len(containers) > 0 {
		container := containers[0]
		if container.State == "running" {
			// Already running
			if !version.Ready {
				h.monitorReadyState(name, versionID, instanceName)
			}
			w.WriteHeader(http.StatusOK)
			return
		}
		// Stopped, try to start
		h.InvalidateVersionCache(name, versionID)
		if err := h.Docker.StartContainer(container.ID); err != nil {
			http.Error(w, fmt.Sprintf("Failed to start existing container: %v", err), http.StatusInternalServerError)
			return
		}
		if !version.Ready {
			h.monitorReadyState(name, versionID, instanceName)
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	// Create Image
	h.InvalidateVersionCache(name, versionID)
	baseImage := "rancher/support-bundle-kit:master-head"
	if err := h.Docker.CreateImage(instanceName, version.BundlePath, baseImage); err != nil {
		http.Error(w, fmt.Sprintf("Failed to create image: %v", err), http.StatusInternalServerError)
		return
	}

	// Run Container
	if err := h.Docker.RunContainer(instanceName, version.BundlePath); err != nil {
		http.Error(w, fmt.Sprintf("Failed to run container: %v", err), http.StatusInternalServerError)
		return
	}

	// Monitor ready state
	if !version.Ready {
		h.monitorReadyState(name, versionID, instanceName)
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleStopSimulator(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	ws, err := h.Store.GetWorkspace(name)
	if err == nil {
		for _, v := range ws.Versions {
			if v.ID == versionID && v.Type == model.VersionTypeRuntime {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
	}

	instanceName := fmt.Sprintf("%s-%s", name, versionID)

	if err := h.Docker.StopContainer(instanceName); err != nil {
		http.Error(w, fmt.Sprintf("Failed to stop container: %v", err), http.StatusInternalServerError)
		return
	}
	h.InvalidateVersionCache(name, versionID)

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleCleanVersionImage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	ws, err := h.Store.GetWorkspace(name)
	if err == nil {
		for _, v := range ws.Versions {
			if v.ID == versionID && v.Type == model.VersionTypeRuntime {
				w.WriteHeader(http.StatusOK)
				return
			}
		}
	}

	instanceName := fmt.Sprintf("%s-%s", name, versionID)

	// Check if container is running
	containers, err := h.Docker.FindRunningContainer(instanceName)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to check container status: %v", err), http.StatusInternalServerError)
		return
	}

	if len(containers) > 0 {
		http.Error(w, "Cannot clean image while simulator is running. Please stop the simulator first.", http.StatusBadRequest)
		return
	}

	// Use cleaner to clean and reset ready state
	h.InvalidateVersionCache(name, versionID)
	if err := h.Cleaner.CleanInstance(instanceName); err != nil {
		http.Error(w, fmt.Sprintf("Failed to clean version: %v", err), http.StatusInternalServerError)
		return
	}

	// Reset ready state after successful clean
	if err := h.ResetVersionReadyState(name, versionID); err != nil {
		http.Error(w, fmt.Sprintf("Failed to reset ready state: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleGetSimulatorStatus(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var targetVersion *model.Version
	for _, v := range ws.Versions {
		if v.ID == versionID {
			targetVersion = &v
			break
		}
	}

	if targetVersion != nil && targetVersion.Type == model.VersionTypeRuntime {
		status := struct {
			Running bool `json:"running"`
			Ready   bool `json:"ready"`
		}{
			Running: true,
			Ready:   true,
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(status)
		return
	}

	instanceName := fmt.Sprintf("%s-%s", name, versionID)

	containers, err := h.Docker.FindRunningContainer(instanceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var ready bool
	for _, v := range ws.Versions {
		if v.ID == versionID {
			ready = v.Ready
			break
		}
	}

	status := struct {
		Running bool `json:"running"`
		Ready   bool `json:"ready"`
	}{
		Running: len(containers) > 0,
		Ready:   ready,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(status)
}

func (h *Handler) handleGetKubeconfig(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var targetVersion *model.Version
	for _, v := range ws.Versions {
		if v.ID == versionID {
			targetVersion = &v
			break
		}
	}

	if targetVersion == nil {
		http.Error(w, "Version not found", http.StatusNotFound)
		return
	}

	if targetVersion.Type == model.VersionTypeRuntime {
		content, err := os.ReadFile(targetVersion.KubeconfigPath)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to read kubeconfig: %v", err), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/x-yaml")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s-%s.kubeconfig\"", name, versionID))
		w.Write(content)
		return
	}

	instanceName := fmt.Sprintf("%s-%s", name, versionID)

	// Check if running
	containers, err := h.Docker.FindRunningContainer(instanceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if len(containers) == 0 {
		http.Error(w, "Simulator not running", http.StatusConflict)
		return
	}

	// Read kubeconfig
	content, err := h.Docker.ReadFile(instanceName, "/root/.sim/admin.kubeconfig")
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to read kubeconfig: %v", err), http.StatusInternalServerError)
		return
	}

	// Update endpoint
	endpoint, port, err := h.Docker.QueryExposedMapping(instanceName)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to query exposed mapping: %v", err), http.StatusInternalServerError)
		return
	}

	config, err := kubeconfig.ConfigureKubeConfig(content, instanceName, endpoint, port)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data, err := clientcmd.Write(*config)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/x-yaml")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s.kubeconfig\"", instanceName))
	w.Write(data)
}

func (h *Handler) handleDeleteVersion(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var versionIndex = -1
	for i, v := range ws.Versions {
		if v.ID == versionID {
			versionIndex = i
			break
		}
	}

	if versionIndex == -1 {
		http.Error(w, "Version not found", http.StatusNotFound)
		return
	}

	// Remove files
	h.InvalidateVersionCache(name, versionID)
	versionPath := filepath.Join(h.DataDir, "workspaces", name, versionID)
	if err := os.RemoveAll(versionPath); err != nil {
		http.Error(w, fmt.Sprintf("Failed to remove files: %v", err), http.StatusInternalServerError)
		return
	}

	// Cleanup code-server directory
	codeServerContainer := "sim-cli-code-server"
	targetDir := fmt.Sprintf("/home/coder/project/%s-%s", name, versionID)
	if _, _, err := h.Docker.ExecContainer(codeServerContainer, []string{"rm", "-rf", targetDir}, nil); err != nil {
		fmt.Printf("Failed to cleanup code-server directory: %v\n", err)
	}

	if ws.Versions[versionIndex].Type != model.VersionTypeRuntime {
		// Remove container and image if exists
		instanceName := fmt.Sprintf("%s-%s", name, versionID)

		// Remove container first
		if err := h.Docker.RemoveContainer(instanceName); err != nil {
			// Log error but continue to cleanup images and files
			fmt.Printf("Failed to remove container %s: %v\n", instanceName, err)
		}

		// Remove images
		_ = h.Docker.RemoveImages(instanceName)
	}

	// Update workspace
	ws.Versions = append(ws.Versions[:versionIndex], ws.Versions[versionIndex+1:]...)

	if err := h.Store.UpdateWorkspace(*ws); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) markVersionReady(workspaceName, versionID string) {
	if err := h.MarkVersionReady(workspaceName, versionID); err != nil {
		fmt.Printf("Failed to mark version ready: %v\n", err)
	}
}

func (h *Handler) monitorReadyState(workspaceName, versionID, instanceName string) {
	go func() {
		if err := h.Docker.WaitForLogMessage(instanceName, "All resources loaded successfully"); err == nil {
			h.MarkVersionReady(workspaceName, versionID)
		} else {
			fmt.Printf("Monitor ready state failed: %v\n", err)
		}
	}()
}

func (h *Handler) BuildWorkspaceKubeconfig(name, versionIDFilter string) ([]byte, []string, error) {
	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		return nil, nil, err
	}

	if len(ws.Versions) == 0 {
		return nil, nil, fmt.Errorf("no versions found in workspace %s", name)
	}

	var kubeconfigs []*api.Config
	var contexts []string

	for _, version := range ws.Versions {
		if versionIDFilter != "" && version.ID != versionIDFilter {
			continue
		}

		instanceName := fmt.Sprintf("%s-%s", name, version.ID)

		if version.Type == model.VersionTypeRuntime {
			content, err := os.ReadFile(version.KubeconfigPath)
			if err != nil {
				continue
			}
			config, err := kubeconfig.ConfigureRuntimeKubeConfig(content, instanceName)
			if err != nil {
				continue
			}
			kubeconfigs = append(kubeconfigs, config)
			contexts = append(contexts, instanceName)
			continue
		}

		containers, err := h.Docker.FindRunningContainer(instanceName)
		if err != nil || len(containers) == 0 {
			continue
		}

		content, err := h.Docker.ReadFile(instanceName, "/root/.sim/admin.kubeconfig")
		if err != nil {
			continue
		}

		endpoint, port, err := h.Docker.QueryExposedMapping(instanceName)
		if err != nil {
			continue
		}

		config, err := kubeconfig.ConfigureKubeConfig(content, instanceName, endpoint, port)
		if err != nil {
			continue
		}

		kubeconfigs = append(kubeconfigs, config)
		contexts = append(contexts, instanceName)
	}

	if len(kubeconfigs) == 0 {
		return nil, nil, fmt.Errorf("no running versions found in workspace %s", name)
	}

	mergedConfig := kubeconfig.MergeAllConfigs(kubeconfigs)
	data, err := clientcmd.Write(*mergedConfig)
	if err != nil {
		return nil, nil, err
	}
	return data, contexts, nil
}

func (h *Handler) handleExportWorkspaceKubeconfig(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	data, _, err := h.BuildWorkspaceKubeconfig(name, "")
	if err != nil {
		if strings.Contains(err.Error(), "no running versions") {
			http.Error(w, err.Error(), http.StatusConflict)
		} else {
			http.Error(w, err.Error(), http.StatusNotFound)
		}
		return
	}

	w.Header().Set("Content-Type", "application/x-yaml")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s-all.kubeconfig\"", name))
	w.Write(data)
}

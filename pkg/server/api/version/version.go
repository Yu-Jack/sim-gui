package version

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/kubeconfig"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"k8s.io/client-go/tools/clientcmd"
)

type Handler struct {
	*service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{Service: svc}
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

const maxUploadRequestBytes int64 = 4 << 30 // 4 GiB total request body limit

func (h *Handler) handleUploadVersion(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := h.Store.GetWorkspace(name); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadRequestBytes)

	// Parse multipart form before acquiring workspace lock so slow network I/O
	// does not block other operations on this workspace.
	if err := r.ParseMultipartForm(100 << 20); err != nil { // 100 MB max memory
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	files := r.MultipartForm.File["file"]
	if len(files) == 0 {
		http.Error(w, "No file uploaded", http.StatusBadRequest)
		return
	}

	unlock := h.LockWorkspace(name)
	defer unlock()

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	versionID := getNextVersionID(ws)
	versionPath := filepath.Join(h.DataDir, "workspaces", name, versionID)

	if err := os.MkdirAll(versionPath, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	cleanupVersionDir := true
	defer func() {
		if cleanupVersionDir {
			_ = os.RemoveAll(versionPath)
		}
	}()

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

	if err := h.Store.MutateWorkspace(name, func(latest *model.Workspace) error {
		latest.Versions = append(latest.Versions, *version)
		return nil
	}); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	cleanupVersionDir = false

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

	unlock := h.LockWorkspace(name)
	defer unlock()

	ws, err := h.Store.GetWorkspace(name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var targetVersion *model.Version
	for i := range ws.Versions {
		if ws.Versions[i].ID == versionID {
			v := ws.Versions[i]
			targetVersion = &v
			break
		}
	}

	if targetVersion == nil {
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

	if targetVersion.Type != model.VersionTypeRuntime {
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

	// Atomically remove version by ID from latest workspace state
	if err := h.Store.MutateWorkspace(name, func(latest *model.Workspace) error {
		for i, v := range latest.Versions {
			if v.ID == versionID {
				latest.Versions = append(latest.Versions[:i], latest.Versions[i+1:]...)
				break
			}
		}
		return nil
	}); err != nil {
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

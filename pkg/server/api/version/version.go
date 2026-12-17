package version

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"k8s.io/client-go/tools/clientcmd"
)

type Handler struct {
	*service.Service
	uploadMu      sync.Mutex
	uploadJobs    map[string]bool
	uploadSlots   chan struct{}
	uploadStorage *service.UploadStorage
}

func (h *Handler) lockUploads(ctx context.Context) (func(), error) {
	h.uploadMu.Lock()
	unlock, err := h.LockUploads(ctx)
	if err != nil {
		h.uploadMu.Unlock()
		return nil, err
	}
	return func() {
		unlock()
		h.uploadMu.Unlock()
	}, nil
}

func (h *Handler) lockUploadsRequest(w http.ResponseWriter, r *http.Request) (func(), bool) {
	unlock, err := h.lockUploads(r.Context())
	if err != nil {
		fmt.Fprintf(os.Stderr, "acquire upload lock: %v\n", err)
		http.Error(w, "upload coordination unavailable", http.StatusServiceUnavailable)
		return nil, false
	}
	return unlock, true
}

func NewHandler(svc *service.Service) *Handler {
	storage := service.NewUploadStorage(svc.DataDir, svc.UserKey)
	if cache := svc.CacheRedis(); cache != nil {
		storage.WithCache(cache)
	}
	if svc.UploadStates != nil {
		storage.WithState(svc.UploadStates, svc.UploadHolder)
	}
	return &Handler{Service: svc, uploadSlots: make(chan struct{}, 1), uploadStorage: storage}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces/{name}/kubeconfig", h.handleExportWorkspaceKubeconfig)
	mux.HandleFunc("POST /api/workspaces/{name}/versions", h.handleUploadVersion)
	h.registerUploadRoutes(mux)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/start", h.handleStartSimulator)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/stop", h.handleStopSimulator)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/status", h.handleGetSimulatorStatus)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/kubeconfig", h.handleGetKubeconfig)
	mux.HandleFunc("DELETE /api/workspaces/{name}/versions/{versionID}", h.handleDeleteVersion)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/clean-image", h.handleCleanVersionImage)
}

const maxUploadRequestBytes int64 = service.UploadMaxBytes // 4 GiB total request body limit

func (h *Handler) handleUploadVersion(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := h.Store.GetWorkspace(name); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadRequestBytes)

	reader, err := r.MultipartReader()
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	staging, err := os.MkdirTemp(h.DataDir, ".version-upload-")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer func() {
		if err := os.RemoveAll(staging); err != nil {
			fmt.Fprintf(os.Stderr, "remove version upload staging directory: %v\n", err)
		}
	}()
	var files []service.VersionUploadFile
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if part.FormName() != "file" || part.FileName() == "" || len(files) >= 4096 {
			part.Close()
			http.Error(w, "invalid upload file", http.StatusBadRequest)
			return
		}
		stagedPath := filepath.Join(staging, fmt.Sprintf("%04d", len(files)))
		dst, err := os.OpenFile(stagedPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			part.Close()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		_, copyErr := io.Copy(dst, part)
		closeErr := dst.Close()
		part.Close()
		if copyErr != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(copyErr, &tooLarge) {
				http.Error(w, "upload exceeds size limit", http.StatusRequestEntityTooLarge)
			} else {
				http.Error(w, "failed to save upload: "+copyErr.Error(), http.StatusBadRequest)
			}
			return
		}
		if closeErr != nil {
			http.Error(w, "failed to close upload: "+closeErr.Error(), http.StatusInternalServerError)
			return
		}
		files = append(files, service.VersionUploadFile{Name: part.FileName(), Path: stagedPath})
	}
	if len(files) == 0 {
		http.Error(w, "No file uploaded", http.StatusBadRequest)
		return
	}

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

	versionID, versionPath, err := h.CreateVersionDir(ws)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	cleanupVersionDir := true
	defer func() {
		if cleanupVersionDir {
			_ = os.RemoveAll(versionPath)
		}
	}()

	version, err := service.PrepareVersionUpload(files, versionPath, versionID)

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

	if _, err := h.GetVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	if err := h.StartVersionSimulator(r.Context(), name, versionID, false); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleStopSimulator(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")
	unlock, err := h.LockWorkspace(r.Context(), name)
	if err != nil {
		http.Error(w, "workspace lock unavailable", http.StatusServiceUnavailable)
		return
	}
	defer unlock()

	version, err := h.GetVersion(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if version.Type == model.VersionTypeRuntime {
		w.WriteHeader(http.StatusOK)
		return
	}

	instanceName := h.InstanceName(name, versionID)

	if err := h.InvalidateVersionCache(name, versionID); err != nil {
		http.Error(w, "executor cache coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := h.Runtime.Stop(r.Context(), instanceName); err != nil {
		http.Error(w, fmt.Sprintf("Failed to stop container: %v", err), http.StatusInternalServerError)
		return
	}
	if err := h.ClearVersionStart(name, versionID); err != nil {
		http.Error(w, fmt.Sprintf("Simulator stopped but failed to save its state: %v", err), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (h *Handler) handleCleanVersionImage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")
	unlock, err := h.LockWorkspace(r.Context(), name)
	if err != nil {
		http.Error(w, "workspace lock unavailable", http.StatusServiceUnavailable)
		return
	}
	defer unlock()

	version, err := h.GetVersion(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if version.Type == model.VersionTypeRuntime {
		w.WriteHeader(http.StatusOK)
		return
	}

	instanceName := h.InstanceName(name, versionID)

	// Check if container is running
	running, err := h.Runtime.Running(r.Context(), instanceName)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to check container status: %v", err), http.StatusInternalServerError)
		return
	}

	if running {
		http.Error(w, "Cannot clean image while simulator is running. Please stop the simulator first.", http.StatusBadRequest)
		return
	}
	if h.Kubernetes != nil {
		active, err := h.Kubernetes.Active(r.Context(), instanceName)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to check simulator deployment: %v", err), http.StatusInternalServerError)
			return
		}
		if active {
			http.Error(w, "Cannot clean image while simulator is starting. Please stop the simulator first.", http.StatusBadRequest)
			return
		}
	}

	// Use cleaner to clean and reset ready state
	if err := h.InvalidateVersionCache(name, versionID); err != nil {
		http.Error(w, "executor cache coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	if err := h.Runtime.Clean(r.Context(), instanceName); err != nil {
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

	if _, err := h.GetVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	status, err := h.SimulatorStatus(r.Context(), name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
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

	instanceName := h.InstanceName(name, versionID)

	// Check if running
	running, err := h.Runtime.Running(r.Context(), instanceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if !running {
		http.Error(w, "Simulator not running", http.StatusConflict)
		return
	}

	// Read kubeconfig
	content, err := h.Runtime.ReadFile(r.Context(), instanceName, "/root/.sim/admin.kubeconfig")
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to read kubeconfig: %v", err), http.StatusInternalServerError)
		return
	}

	// Update endpoint
	endpoint, port, err := h.Runtime.Endpoint(r.Context(), instanceName)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to query exposed mapping: %v", err), http.StatusInternalServerError)
		return
	}

	config, err := h.ConfigureSimulatorKubeconfig(content, fmt.Sprintf("%s-%s", name, versionID), endpoint, port)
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

	if err := h.InvalidateVersionCache(name, versionID); err != nil {
		http.Error(w, "executor cache coordination unavailable", http.StatusServiceUnavailable)
		return
	}
	if targetVersion.Type != model.VersionTypeRuntime {
		instanceName := h.InstanceName(name, versionID)
		if err := h.Runtime.Clean(r.Context(), instanceName); err != nil {
			http.Error(w, fmt.Sprintf("Failed to clean simulator %s: %v", instanceName, err), http.StatusInternalServerError)
			return
		}
	}

	// Cleanup code-server directory
	if err := h.RemoveCodeServerDirectory(r.Context(), name, versionID); err != nil {
		if h.Kubernetes != nil {
			http.Error(w, fmt.Sprintf("Failed to cleanup code-server directory: %v", err), http.StatusInternalServerError)
			return
		}
		fmt.Printf("Failed to cleanup code-server directory: %v\n", err)
	}

	// Remove files
	versionPath := filepath.Join(h.DataDir, "workspaces", name, versionID)
	if err := os.RemoveAll(versionPath); err != nil {
		http.Error(w, fmt.Sprintf("Failed to remove files: %v", err), http.StatusInternalServerError)
		return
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

func (h *Handler) handleExportWorkspaceKubeconfig(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")

	data, _, err := h.BuildWorkspaceKubeconfig(name, "")
	if err != nil {
		if strings.Contains(err.Error(), "no running versions") {
			http.Error(w, err.Error(), http.StatusConflict)
		} else if os.IsNotExist(err) || strings.Contains(err.Error(), "no versions found") {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}

	w.Header().Set("Content-Type", "application/x-yaml")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s-all.kubeconfig\"", name))
	w.Write(data)
}

package codeserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

func (h *Handler) handleStartKubernetesCodeServer(w http.ResponseWriter, r *http.Request, name, versionID string) {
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
		http.Error(w, "code-server requires a support bundle", http.StatusBadRequest)
		return
	}
	if err := utils.ValidatePathSegment("workspace", name); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if err := utils.ValidatePathSegment("version", versionID); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	baseURL, err := h.StartKubernetesCodeServer(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	projectRoot := h.Kubernetes.CodeServerProjectDir()
	projectDir := filepath.Join(projectRoot, h.UserKey, name)
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		http.Error(w, fmt.Sprintf("failed to create editor workspace: %v", err), http.StatusInternalServerError)
		return
	}
	root, err := filepath.EvalSymlinks(projectRoot)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	resolved, err := filepath.EvalSymlinks(projectDir)
	if err != nil || resolved != filepath.Join(root, h.UserKey, name) {
		http.Error(w, "editor workspace contains a symbolic link", http.StatusInternalServerError)
		return
	}
	dirName := versionID
	targetPath := filepath.Join(projectDir, dirName)
	info, err := os.Lstat(targetPath)
	if err == nil && !info.IsDir() {
		http.Error(w, "code-server workspace path is not a directory", http.StatusInternalServerError)
		return
	}
	if err != nil && !os.IsNotExist(err) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if os.IsNotExist(err) {
		if err := prepareKubernetesEditorWorkspace(projectDir, dirName, version.BundlePath); err != nil {
			http.Error(w, fmt.Sprintf("failed to prepare code-server workspace: %v", err), http.StatusInternalServerError)
			return
		}
	}
	targetDir := h.CodeServerPath(name, versionID)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"url":    buildCodeServerFolderURL(baseURL, targetDir),
		"folder": targetDir,
	})
}

func prepareKubernetesEditorWorkspace(projectDir, dirName, bundlePath string) error {
	tempDir, err := os.MkdirTemp(projectDir, ".extract-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tempDir)
	extractDir := filepath.Join(tempDir, dirName)
	if err := os.Mkdir(extractDir, 0o755); err != nil {
		return err
	}
	src, err := os.Open(bundlePath)
	if err != nil {
		return err
	}
	defer src.Close()
	dest, err := os.Create(filepath.Join(extractDir, "bundle.zip"))
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(dest, src)
	closeErr := dest.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := recursiveExtract(extractDir); err != nil {
		return err
	}
	if err := filepath.Walk(extractDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected symbolic link in editor workspace")
		}
		if err := os.Chmod(path, 0o755); err != nil {
			return err
		}
		return os.Chown(path, 1000, 1000)
	}); err != nil {
		return err
	}
	return os.Rename(extractDir, filepath.Join(projectDir, dirName))
}

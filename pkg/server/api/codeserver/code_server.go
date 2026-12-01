package codeserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

type Handler struct {
	*service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{Service: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/code-server", h.handleStartCodeServer)
}

const maxExtractDepth = 5

func (h *Handler) handleStartCodeServer(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	// Validate workspace and version exist in store before touching the filesystem
	if _, err := h.GetVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	// Find bundle file
	versionPath := filepath.Join(h.DataDir, "workspaces", name, versionID)
	entries, err := os.ReadDir(versionPath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	var bundlePath string
	for _, entry := range entries {
		if !entry.IsDir() && entry.Name() != "extracted" {
			bundlePath = filepath.Join(versionPath, entry.Name())
			break
		}
	}

	if bundlePath == "" {
		http.Error(w, "Bundle file not found", http.StatusNotFound)
		return
	}

	instanceName := "sim-cli-code-server"

	url, _, err := h.Docker.RunCodeServer(instanceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Check if directory already exists in container
	targetDir := fmt.Sprintf("/home/coder/project/%s-%s", name, versionID)
	if _, _, err := h.Docker.ExecContainer(instanceName, []string{"test", "-d", targetDir}, nil); err == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"url": url,
		})
		return
	}

	// Prepare temp directory for extraction
	tempRoot, err := os.MkdirTemp("", "sim-cli-extract")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tempRoot)

	extractDirName := fmt.Sprintf("%s-%s", name, versionID)
	extractDirPath := filepath.Join(tempRoot, extractDirName)
	if err := os.Mkdir(extractDirPath, 0755); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Copy bundle to temp dir
	srcFile, err := os.Open(bundlePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer srcFile.Close()

	destBundlePath := filepath.Join(extractDirPath, filepath.Base(bundlePath))
	destFile, err := os.Create(destBundlePath)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// We close explicitly later, but defer just in case
	defer destFile.Close()

	if _, err := io.Copy(destFile, srcFile); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	destFile.Close()

	// Recursive extract
	if err := recursiveExtract(extractDirPath); err != nil {
		http.Error(w, fmt.Sprintf("Extraction failed: %v", err), http.StatusInternalServerError)
		return
	}

	// Fix permissions on host before copying
	// We use chmod -R 755 to ensure directories are accessible and files are readable
	cmdChmod := exec.Command("chmod", "-R", "755", tempRoot)
	if output, err := cmdChmod.CombinedOutput(); err != nil {
		http.Error(w, fmt.Sprintf("Failed to chmod extracted files: %v, output: %s", err, string(output)), http.StatusInternalServerError)
		return
	}

	// Ensure parent directory exists in container
	_, _, err = h.Docker.ExecContainer(instanceName, []string{"mkdir", "-p", "/home/coder/project"}, nil)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to create directory: %v", err), http.StatusInternalServerError)
		return
	}

	// Copy extracted directory to container
	cmdCp := exec.Command("docker", "cp", extractDirPath, fmt.Sprintf("%s:/home/coder/project/", instanceName))
	if output, err := cmdCp.CombinedOutput(); err != nil {
		http.Error(w, fmt.Sprintf("Failed to copy files via docker cp: %v, output: %s", err, string(output)), http.StatusInternalServerError)
		return
	}

	// Fix permissions
	_, _, err = h.Docker.ExecContainer(instanceName, []string{"sudo", "chown", "coder:coder", "-R", "/home/coder/project"}, nil)
	if err != nil {
		http.Error(w, fmt.Sprintf("Failed to fix permissions: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"url": url,
	})
}

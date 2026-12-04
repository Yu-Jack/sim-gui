package codeserver

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

type Handler struct {
	*service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{Service: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/code-server", h.handleStartCodeServer)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/code-server/open", h.handleOpenCodeServerFile)
}

const (
	maxExtractDepth       = 5
	codeServerInstance    = "sim-cli-code-server"
	resolveFilePathScript = `
BASE="$1"
REL="$2"
if [ -f "$BASE/$REL" ]; then
  printf '%s\n' "$BASE/$REL"
  exit 0
fi
for d in "$BASE"/*; do
  if [ -d "$d" ] && [ -f "$d/$REL" ]; then
    printf '%s\n' "$d/$REL"
    exit 0
  fi
done
exit 1
`
	openViaRemoteCLIScript = `
TARGET="$1"
LINE="$2"
REMOTE_CLI="/usr/lib/code-server/lib/vscode/bin/remote-cli/code-server"
if [ ! -x "$REMOTE_CLI" ]; then
  echo "remote-cli not found at $REMOTE_CLI" >&2
  exit 1
fi
ARG="$TARGET"
if [ "$LINE" -gt 0 ] 2>/dev/null; then
  ARG="${TARGET}:${LINE}"
fi
for sock in $(ls -t /tmp/vscode-ipc-*.sock 2>/dev/null); do
  if [ "$LINE" -gt 0 ] 2>/dev/null; then
    if VSCODE_IPC_HOOK_CLI="$sock" "$REMOTE_CLI" -r -g "$ARG" 2>/dev/null; then
      exit 0
    fi
  else
    if VSCODE_IPC_HOOK_CLI="$sock" "$REMOTE_CLI" -r "$ARG" 2>/dev/null; then
      exit 0
    fi
  fi
done
echo "no active VS Code Web IPC socket found (wait for editor to finish loading and retry)" >&2
exit 1
`
)

func buildCodeServerFolderURL(baseURL, folder string) string {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return baseURL
	}
	q := parsed.Query()
	q.Set("folder", folder)
	parsed.RawQuery = q.Encode()
	return parsed.String()
}

func (h *Handler) handleStartCodeServer(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	// Validate workspace and version exist in store before touching the filesystem
	if _, err := h.GetVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if h.Kubernetes != nil {
		h.handleStartKubernetesCodeServer(w, r, name, versionID)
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

	instanceName := codeServerInstance

	baseURL, _, err := h.Docker.RunCodeServer(instanceName)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Check if directory already exists in container
	targetDir := fmt.Sprintf("/home/coder/project/%s-%s", name, versionID)
	folderURL := buildCodeServerFolderURL(baseURL, targetDir)
	if _, _, err := h.Docker.ExecContainer(instanceName, []string{"test", "-d", targetDir}, nil); err == nil {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"url":    folderURL,
			"folder": targetDir,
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
		"url":    folderURL,
		"folder": targetDir,
	})
}

func (h *Handler) handleOpenCodeServerFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	if _, err := h.GetVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var req struct {
		Path string `json:"path"`
		Line int    `json:"line"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	cleanRel, err := utils.ValidateRelativeLogPath(req.Path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	running, err := h.CodeServerRunning(r.Context())
	if err != nil {
		http.Error(w, fmt.Sprintf("failed to check code-server: %v", err), http.StatusInternalServerError)
		return
	}
	if !running {
		http.Error(w, "code-server container is not running", http.StatusConflict)
		return
	}

	baseDir := fmt.Sprintf("/home/coder/project/%s-%s", name, versionID)
	stdout, _, err := h.ExecCodeServerContext(r.Context(), []string{
		"sh", "-c", resolveFilePathScript, "_", baseDir, cleanRel,
	}, nil)
	resolvedPath := strings.TrimSpace(stdout)
	if err != nil || resolvedPath == "" {
		http.Error(w, fmt.Sprintf("file %q not found in code-server workspace %s-%s", cleanRel, name, versionID), http.StatusNotFound)
		return
	}

	lineArg := "0"
	if req.Line > 0 {
		lineArg = fmt.Sprintf("%d", req.Line)
	}

	_, stderr, err := h.ExecCodeServerContext(r.Context(), []string{
		"sh", "-c", openViaRemoteCLIScript, "_", resolvedPath, lineArg,
	}, nil)
	if err != nil {
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = err.Error()
		}
		http.Error(w, fmt.Sprintf("failed to open file in code-server: %s", msg), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"opened":        true,
		"containerPath": resolvedPath,
		"line":          req.Line,
	})
}

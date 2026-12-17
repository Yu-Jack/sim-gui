package diagnostics

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

type Handler struct {
	*service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{Service: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/diagnostics/schema", h.handleGetDiagnosticsSchema)
	mux.HandleFunc("GET /api/workspaces/{name}/diagnostics/overview/compare", h.handleGetDiagnosticsOverviewCompare)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/overview", h.handleGetDiagnosticsOverview)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/vms", h.handleGetDiagnosticsVMs)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/migration-vms", h.handleGetDiagnosticsMigrationVMs)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/vm", h.handleGetDiagnosticsVM)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/storage", h.handleGetDiagnosticsStorage)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/upgrade", h.handleGetDiagnosticsUpgrade)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/network", h.handleGetDiagnosticsNetwork)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/drain", h.handleGetDiagnosticsDrain)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/logs", h.handleGetDiagnosticsLogs)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/logs/content", h.handleGetDiagnosticsLogContent)
}

type diagnosticRunner func(exec executor.Executor, version model.Version, workspaceName string) (*diagnostics.DiagnosticReport, error)

func (h *Handler) prepareVersionExecutor(r *http.Request) (string, string, *model.Version, executor.Executor, int, error) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("refresh")), "true") {
		if err := h.InvalidateVersionCache(name, versionID); err != nil {
			return name, versionID, nil, nil, http.StatusServiceUnavailable, err
		}
	}

	version, err := h.GetVersion(name, versionID)
	if err != nil {
		return name, versionID, nil, nil, http.StatusNotFound, err
	}

	exec, err := h.GetExecutorContext(r.Context(), name, versionID)
	if err != nil {
		return name, versionID, version, nil, http.StatusBadRequest, err
	}

	return name, versionID, version, exec, http.StatusOK, nil
}

func (h *Handler) runDiagnosticHandler(w http.ResponseWriter, r *http.Request, run diagnosticRunner) {
	name, _, version, exec, statusCode, err := h.prepareVersionExecutor(r)
	if err != nil {
		http.Error(w, err.Error(), statusCode)
		return
	}

	report, err := run(exec, *version, name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeDiagnosticResponse(w, r, report)
}

func (h *Handler) handleGetDiagnosticsSchema(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(diagnostics.BuildSchema())
}

func (h *Handler) handleGetDiagnosticsOverview(w http.ResponseWriter, r *http.Request) {
	h.runDiagnosticHandler(w, r, diagnostics.RunOverview)
}

func (h *Handler) handleGetDiagnosticsVMs(w http.ResponseWriter, r *http.Request) {
	_, _, _, exec, statusCode, err := h.prepareVersionExecutor(r)
	if err != nil {
		http.Error(w, err.Error(), statusCode)
		return
	}

	inv, err := diagnostics.ListVMInventory(exec)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inv)
}

func (h *Handler) handleGetDiagnosticsMigrationVMs(w http.ResponseWriter, r *http.Request) {
	_, _, _, exec, statusCode, err := h.prepareVersionExecutor(r)
	if err != nil {
		http.Error(w, err.Error(), statusCode)
		return
	}

	inv, err := diagnostics.ListMigrationVMInventory(exec)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(inv)
}

func (h *Handler) handleGetDiagnosticsVM(w http.ResponseWriter, r *http.Request) {
	namespace := strings.TrimSpace(r.URL.Query().Get("namespace"))
	vmName := strings.TrimSpace(r.URL.Query().Get("vmName"))
	if vmName == "" {
		vmName = strings.TrimSpace(r.URL.Query().Get("name"))
	}
	if namespace == "" || vmName == "" {
		http.Error(w, "namespace and vmName query parameters are required", http.StatusBadRequest)
		return
	}

	h.runDiagnosticHandler(w, r, func(exec executor.Executor, version model.Version, workspaceName string) (*diagnostics.DiagnosticReport, error) {
		return diagnostics.RunVMInspector(exec, version, workspaceName, namespace, vmName)
	})
}

func (h *Handler) handleGetDiagnosticsStorage(w http.ResponseWriter, r *http.Request) {
	h.runDiagnosticHandler(w, r, diagnostics.RunStorageDiagnostics)
}

func (h *Handler) handleGetDiagnosticsUpgrade(w http.ResponseWriter, r *http.Request) {
	h.runDiagnosticHandler(w, r, diagnostics.RunUpgradeDiagnostics)
}

func (h *Handler) handleGetDiagnosticsNetwork(w http.ResponseWriter, r *http.Request) {
	h.runDiagnosticHandler(w, r, diagnostics.RunNetworkDiagnostics)
}

func (h *Handler) handleGetDiagnosticsDrain(w http.ResponseWriter, r *http.Request) {
	targetNode := strings.TrimSpace(r.URL.Query().Get("node"))
	h.runDiagnosticHandler(w, r, func(exec executor.Executor, version model.Version, workspaceName string) (*diagnostics.DiagnosticReport, error) {
		return diagnostics.RunDrainDiagnostics(exec, version, workspaceName, targetNode)
	})
}

func (h *Handler) handleGetDiagnosticsLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if query == "" {
		http.Error(w, "query parameter is required", http.StatusBadRequest)
		return
	}

	version, err := h.GetVersion(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	report, err := diagnostics.RunLogScanner(*version, name, diagnostics.LogScanOptions{
		Query:            query,
		Node:             r.URL.Query().Get("node"),
		Namespace:        r.URL.Query().Get("namespace"),
		Pod:              r.URL.Query().Get("pod"),
		Scope:            r.URL.Query().Get("scope"),
		MaxPerFile:       parseOptionalIntQuery(r, "maxPerFile"),
		MaxLineLength:    parseOptionalIntQuery(r, "maxLineLength"),
		ContainerExec:    h.GetCodeServerExecutorContext(r.Context()),
		ContainerBaseDir: h.CodeServerPath(name, versionID),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeDiagnosticResponse(w, r, report)
}

func (h *Handler) handleGetDiagnosticsLogContent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	version, err := h.GetVersion(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	var runtimeExec executor.Executor
	if version.Type == model.VersionTypeRuntime {
		runtimeExec, _ = h.GetExecutorContext(r.Context(), name, versionID)
	}

	podName := strings.TrimSpace(r.URL.Query().Get("podName"))
	if podName == "" {
		podName = strings.TrimSpace(r.URL.Query().Get("pod"))
	}

	res, err := diagnostics.ReadLogContent(*version, diagnostics.LogReadOptions{
		Path:             r.URL.Query().Get("path"),
		Namespace:        r.URL.Query().Get("namespace"),
		PodName:          podName,
		Container:        r.URL.Query().Get("container"),
		Node:             r.URL.Query().Get("node"),
		LogFile:          r.URL.Query().Get("logFile"),
		AroundLine:       parseOptionalIntQuery(r, "aroundLine"),
		ContextLines:     parseOptionalIntQuery(r, "contextLines"),
		StartLine:        parseOptionalIntQuery(r, "startLine"),
		EndLine:          parseOptionalIntQuery(r, "endLine"),
		TailLines:        parseOptionalIntQuery(r, "tailLines"),
		RuntimeExec:      runtimeExec,
		ContainerExec:    h.GetCodeServerExecutorContext(r.Context()),
		ContainerBaseDir: h.CodeServerPath(name, versionID),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if wantsMarkdown(r) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Write([]byte(diagnostics.FormatLogContentMarkdown(name, versionID, res)))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(res)
}

func writeDiagnosticResponse(w http.ResponseWriter, r *http.Request, report *diagnostics.DiagnosticReport) {
	if wantsMarkdown(r) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Write([]byte(diagnostics.FormatMarkdown(report)))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(report)
}

func parseOptionalIntQuery(r *http.Request, key string) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}

func wantsMarkdown(r *http.Request) bool {
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "markdown" || format == "md" {
		return true
	}
	if format == "json" {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	return strings.Contains(accept, "text/markdown")
}

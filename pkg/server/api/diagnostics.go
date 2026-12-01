package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type diagnosticRunner func(exec executor.Executor, version model.Version, workspaceName string) (*diagnostics.DiagnosticReport, error)

func (s *Server) runDiagnosticHandler(w http.ResponseWriter, r *http.Request, run diagnosticRunner) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("refresh")), "true") {
		s.invalidateVersionCache(name, versionID)
	}

	version, err := s.getVersion(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	exec, err := s.GetExecutor(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	report, err := run(exec, *version, name)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeDiagnosticResponse(w, r, report)
}

func (s *Server) handleGetDiagnosticsSchema(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(diagnostics.BuildSchema())
}

func (s *Server) handleGetDiagnosticsOverview(w http.ResponseWriter, r *http.Request) {
	s.runDiagnosticHandler(w, r, diagnostics.RunOverview)
}

func (s *Server) handleGetDiagnosticsVMs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("refresh")), "true") {
		s.invalidateVersionCache(name, versionID)
	}

	if _, err := s.getVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	exec, err := s.GetExecutor(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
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

func (s *Server) handleGetDiagnosticsMigrationVMs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")

	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("refresh")), "true") {
		s.invalidateVersionCache(name, versionID)
	}

	if _, err := s.getVersion(name, versionID); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	exec, err := s.GetExecutor(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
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

func (s *Server) handleGetDiagnosticsVM(w http.ResponseWriter, r *http.Request) {
	namespace := strings.TrimSpace(r.URL.Query().Get("namespace"))
	vmName := strings.TrimSpace(r.URL.Query().Get("vmName"))
	if vmName == "" {
		vmName = strings.TrimSpace(r.URL.Query().Get("name"))
	}
	if namespace == "" || vmName == "" {
		http.Error(w, "namespace and vmName query parameters are required", http.StatusBadRequest)
		return
	}

	s.runDiagnosticHandler(w, r, func(exec executor.Executor, version model.Version, workspaceName string) (*diagnostics.DiagnosticReport, error) {
		return diagnostics.RunVMInspector(exec, version, workspaceName, namespace, vmName)
	})
}

func (s *Server) handleGetDiagnosticsStorage(w http.ResponseWriter, r *http.Request) {
	s.runDiagnosticHandler(w, r, diagnostics.RunStorageDiagnostics)
}

func (s *Server) handleGetDiagnosticsUpgrade(w http.ResponseWriter, r *http.Request) {
	s.runDiagnosticHandler(w, r, diagnostics.RunUpgradeDiagnostics)
}

func (s *Server) handleGetDiagnosticsNetwork(w http.ResponseWriter, r *http.Request) {
	s.runDiagnosticHandler(w, r, diagnostics.RunNetworkDiagnostics)
}

func (s *Server) handleGetDiagnosticsDrain(w http.ResponseWriter, r *http.Request) {
	targetNode := strings.TrimSpace(r.URL.Query().Get("node"))
	s.runDiagnosticHandler(w, r, func(exec executor.Executor, version model.Version, workspaceName string) (*diagnostics.DiagnosticReport, error) {
		return diagnostics.RunDrainDiagnostics(exec, version, workspaceName, targetNode)
	})
}

func (s *Server) handleGetDiagnosticsLogs(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	versionID := r.PathValue("versionID")
	query := strings.TrimSpace(r.URL.Query().Get("query"))
	if query == "" {
		http.Error(w, "query parameter is required", http.StatusBadRequest)
		return
	}

	version, err := s.getVersion(name, versionID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	maxPerFile := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("maxPerFile")); raw != "" {
		if n, parseErr := strconv.Atoi(raw); parseErr == nil {
			maxPerFile = n
		}
	}

	report, err := diagnostics.RunLogScanner(*version, name, diagnostics.LogScanOptions{
		Query:            query,
		Node:             r.URL.Query().Get("node"),
		Scope:            r.URL.Query().Get("scope"),
		MaxPerFile:       maxPerFile,
		ContainerExec:    s.getCodeServerExecutor(),
		ContainerBaseDir: fmt.Sprintf("/home/coder/project/%s-%s", name, versionID),
	})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	writeDiagnosticResponse(w, r, report)
}

func (s *Server) getCodeServerExecutor() executor.Executor {
	const codeServerInstance = "sim-cli-code-server"
	containers, err := s.docker.FindRunningContainer(codeServerInstance)
	if err != nil || len(containers) == 0 {
		return nil
	}
	return executor.NewContainerExecutor(s.docker, codeServerInstance)
}

func (s *Server) getVersion(workspaceName, versionID string) (*model.Version, error) {
	ws, err := s.store.GetWorkspace(workspaceName)
	if err != nil {
		return nil, err
	}
	for i := range ws.Versions {
		if ws.Versions[i].ID == versionID {
			return &ws.Versions[i], nil
		}
	}
	return nil, fmt.Errorf("version %s not found in workspace %s", versionID, workspaceName)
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

func writeDiagnosticResponse(w http.ResponseWriter, r *http.Request, report *diagnostics.DiagnosticReport) {
	if wantsMarkdown(r) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Write([]byte(diagnostics.FormatMarkdown(report)))
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(report)
}

package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/docker"
	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/store"
	"github.com/Yu-Jack/sim-gui/pkg/updater"
)

const defaultExecCacheMaxMB = 128

type Server struct {
	store     store.Storage
	dataDir   string
	docker    *docker.Client
	cleaner   *docker.Cleaner
	updater   *updater.Updater
	execCache *executor.ExecCache
}

func parseExecCacheMaxBytes() int64 {
	raw := strings.TrimSpace(os.Getenv("SIM_GUI_CACHE_MAX_MB"))
	if raw == "" {
		return defaultExecCacheMaxMB * 1024 * 1024
	}
	mb, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || mb < 0 {
		return defaultExecCacheMaxMB * 1024 * 1024
	}
	return mb * 1024 * 1024
}

func NewServer(store store.Storage, dataDir string, upd *updater.Updater) (*Server, error) {
	cli, err := docker.NewClient(context.Background())
	if err != nil {
		return nil, err
	}

	// Pull code-server image
	if err := cli.PullImage("codercom/code-server:latest"); err != nil {
		fmt.Printf("Failed to pull code-server image: %v\n", err)
	}

	if err := cli.PullImage("rancher/support-bundle-kit:master-head"); err != nil {
		fmt.Printf("Failed to pull support-bundle-kit image: %v\n", err)
	}

	cleaner := docker.NewCleaner(cli)

	return &Server{
		store:     store,
		dataDir:   dataDir,
		docker:    cli,
		cleaner:   cleaner,
		updater:   upd,
		execCache: executor.NewExecCache(parseExecCacheMaxBytes()),
	}, nil
}

func (s *Server) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/workspaces", s.handleListWorkspaces)
	mux.HandleFunc("POST /api/workspaces", s.handleCreateWorkspace)
	mux.HandleFunc("GET /api/workspaces/{name}", s.handleGetWorkspace)
	mux.HandleFunc("DELETE /api/workspaces/{name}", s.handleDeleteWorkspace)
	mux.HandleFunc("PUT /api/workspaces/{name}", s.handleRenameWorkspace)
	mux.HandleFunc("GET /api/workspaces/{name}/kubeconfig", s.handleExportWorkspaceKubeconfig)
	mux.HandleFunc("POST /api/workspaces/{name}/clean-all", s.handleCleanAllWorkspaceImages)
	mux.HandleFunc("POST /api/clean-all", s.handleCleanAllImages)
	mux.HandleFunc("POST /api/workspaces/{name}/resource-history", s.handleGetResourceHistory)
	mux.HandleFunc("GET /api/workspaces/{name}/namespaces", s.handleGetNamespaces)
	mux.HandleFunc("GET /api/workspaces/{name}/resource-types", s.handleGetResourceTypes)
	mux.HandleFunc("GET /api/workspaces/{name}/resources", s.handleGetResources)
	mux.HandleFunc("POST /api/workspaces/{name}/vm-pods", s.handleGetVMPods)
	mux.HandleFunc("POST /api/workspaces/{name}/live-migration-check", s.handleCheckLiveMigration)

	// Diagnostics Suite API (UI + AI Skill integration)
	mux.HandleFunc("GET /api/diagnostics/schema", s.handleGetDiagnosticsSchema)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/overview", s.handleGetDiagnosticsOverview)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/vms", s.handleGetDiagnosticsVMs)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/migration-vms", s.handleGetDiagnosticsMigrationVMs)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/vm", s.handleGetDiagnosticsVM)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/storage", s.handleGetDiagnosticsStorage)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/upgrade", s.handleGetDiagnosticsUpgrade)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/network", s.handleGetDiagnosticsNetwork)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/drain", s.handleGetDiagnosticsDrain)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/logs", s.handleGetDiagnosticsLogs)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/logs/content", s.handleGetDiagnosticsLogContent)

	// Streamable HTTP MCP endpoint for AI agents and Skills
	mux.Handle("/mcp", s.newMCPHandler())

	mux.HandleFunc("POST /api/workspaces/{name}/versions", s.handleUploadVersion)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/start", s.handleStartSimulator)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/stop", s.handleStopSimulator)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/status", s.handleGetSimulatorStatus)
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/kubeconfig", s.handleGetKubeconfig)
	mux.HandleFunc("DELETE /api/workspaces/{name}/versions/{versionID}", s.handleDeleteVersion)
	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/clean-image", s.handleCleanVersionImage)

	mux.HandleFunc("POST /api/workspaces/{name}/versions/{versionID}/code-server", s.handleStartCodeServer)

	// Update check endpoint
	mux.HandleFunc("GET /api/update-status", s.handleGetUpdateStatus)
}

package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/updater"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Backend defines the server capabilities required by MCP tools.
// *service.Service implements this interface; keeping the dependency one-way
// (server -> mcp -> api) avoids circular imports between api and mcp.
type Backend interface {
	ListWorkspaces() ([]model.Workspace, error)
	GetDataDir() string
	GetVersion(workspaceName, versionID string) (*model.Version, error)
	IsVersionRunning(workspaceName string, v model.Version) bool
	GetExecutorContext(ctx context.Context, workspaceName, versionID string) (executor.Executor, error)
	GetCodeServerExecutorContext(ctx context.Context) executor.Executor
	CodeServerPath(workspaceName, versionID string) string
	InvalidateVersionCache(workspaceName, versionID string)
	BuildWorkspaceKubeconfig(workspaceName, versionIDFilter string) ([]byte, []string, error)
	CollectResourceHistory(ctx context.Context, workspaceName, resourceRef string) ([]service.ResourceVersionResult, error)
	CheckLiveMigration(ctx context.Context, workspaceName, versionID, namespace, podName string) service.LiveMigrationCheckResult
	GetResources(ctx context.Context, workspaceName, versionID string, req service.GetResourcesRequest) (*service.GetResourcesResult, error)
	GetVMPods(ctx context.Context, workspaceName, versionID, namespace, vmName string) service.VirtualMachinePodsResult
	ImportBundles(ctx context.Context, req service.ImportBundlesRequest) (*service.ImportBundlesResult, error)
	StartVersionSimulator(ctx context.Context, workspaceName, versionID string, waitReady bool) error
}

type diagnosticRunner func(exec executor.Executor, version model.Version, workspaceName string) (*diagnostics.DiagnosticReport, error)

type handler struct {
	backend Backend
}

// NewHandler creates the Streamable HTTP MCP handler wired to the given Backend.
func NewHandler(backend Backend) http.Handler {
	h := &handler{backend: backend}

	mcpServer := sdkmcp.NewServer(&sdkmcp.Implementation{
		Name:    "sim-gui",
		Version: updater.CurrentVersion(),
	}, nil)

	h.registerWorkspaceTools(mcpServer)
	h.registerDiagnosticTools(mcpServer)
	h.registerLogTools(mcpServer)
	h.registerResourceTools(mcpServer)

	return sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
		return mcpServer
	}, &sdkmcp.StreamableHTTPOptions{
		Stateless: true,
	})
}

func (h *handler) runDiagnostic(ctx context.Context, workspace, versionID, format string, refresh bool, run diagnosticRunner) (*sdkmcp.CallToolResult, any, error) {
	if refresh {
		h.backend.InvalidateVersionCache(workspace, versionID)
	}
	version, err := h.backend.GetVersion(workspace, versionID)
	if err != nil {
		return nil, nil, err
	}
	exec, err := h.backend.GetExecutorContext(ctx, workspace, versionID)
	if err != nil {
		return nil, nil, err
	}
	report, err := run(exec, *version, workspace)
	if err != nil {
		return nil, nil, err
	}
	return formatDiagnosticResult(report, format)
}

func formatDiagnosticResult(report *diagnostics.DiagnosticReport, format string) (*sdkmcp.CallToolResult, any, error) {
	if strings.EqualFold(strings.TrimSpace(format), "json") {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return nil, nil, err
		}
		// Also expose the report as structuredContent so agents can consume fields directly.
		return textToolResult(string(raw)), report, nil
	}
	return textToolResult(diagnostics.FormatMarkdown(report)), nil, nil
}

func textToolResult(text string) *sdkmcp.CallToolResult {
	return &sdkmcp.CallToolResult{
		Content: []sdkmcp.Content{
			&sdkmcp.TextContent{Text: text},
		},
	}
}

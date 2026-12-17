package mcp

import (
	"context"
	"encoding/json"
	"fmt"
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
	InvalidateVersionCache(workspaceName, versionID string) error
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

type toolRegistry struct {
	server    *sdkmcp.Server
	names     map[string]struct{}
	chatTools ChatToolPolicy
}

// ChatToolPolicy contains the tools explicitly permitted for dashboard chat.
type ChatToolPolicy struct {
	names map[string]struct{}
}

// Allows reports whether a registered tool is permitted in dashboard chat.
func (p ChatToolPolicy) Allows(name string) bool {
	_, ok := p.names[name]
	return ok
}

// Select verifies that every chat tool is present exactly once and excludes all other tools.
func (p ChatToolPolicy) Select(tools []*sdkmcp.Tool) ([]*sdkmcp.Tool, error) {
	if len(p.names) == 0 {
		return nil, fmt.Errorf("no chat tools registered")
	}
	selected := make([]*sdkmcp.Tool, 0, len(p.names))
	seen := make(map[string]struct{}, len(p.names))
	for _, tool := range tools {
		if tool == nil {
			return nil, fmt.Errorf("nil MCP tool")
		}
		if !p.Allows(tool.Name) {
			continue
		}
		if _, ok := seen[tool.Name]; ok {
			return nil, fmt.Errorf("duplicate chat tool %q", tool.Name)
		}
		seen[tool.Name] = struct{}{}
		selected = append(selected, tool)
	}
	if len(selected) != len(p.names) {
		return nil, fmt.Errorf("expected %d chat tools, got %d", len(p.names), len(selected))
	}
	return selected, nil
}

// Chat access is an explicit opt-in; MCP read-only tools may still expose sensitive data.
func addTool[In, Out any](registry *toolRegistry, chatAllowed bool, tool *sdkmcp.Tool, handler sdkmcp.ToolHandlerFor[In, Out]) {
	if _, ok := registry.names[tool.Name]; ok {
		panic(fmt.Sprintf("duplicate MCP tool %q", tool.Name))
	}
	registry.names[tool.Name] = struct{}{}
	sdkmcp.AddTool(registry.server, tool, handler)
	if chatAllowed {
		registry.chatTools.names[tool.Name] = struct{}{}
	}
}

// NewHandler creates the Streamable HTTP MCP handler wired to the given Backend.
func NewHandler(backend Backend) http.Handler {
	mcpServer := NewServer(backend)
	return sdkmcp.NewStreamableHTTPHandler(func(_ *http.Request) *sdkmcp.Server {
		return mcpServer
	}, &sdkmcp.StreamableHTTPOptions{
		Stateless: true,
	})
}

// NewServer creates the MCP tool registry for the given scoped backend.
func NewServer(backend Backend) *sdkmcp.Server {
	server, _ := NewServerWithChatTools(backend)
	return server
}

// NewServerWithChatTools creates the MCP registry and its chat tool policy.
func NewServerWithChatTools(backend Backend) (*sdkmcp.Server, ChatToolPolicy) {
	h := &handler{backend: backend}

	registry := &toolRegistry{
		server: sdkmcp.NewServer(&sdkmcp.Implementation{
			Name:    "sim-gui",
			Version: updater.CurrentVersion(),
		}, nil),
		names:     make(map[string]struct{}),
		chatTools: ChatToolPolicy{names: make(map[string]struct{})},
	}

	h.registerWorkspaceTools(registry)
	h.registerDiagnosticTools(registry)
	h.registerLogTools(registry)
	h.registerResourceTools(registry)

	return registry.server, registry.chatTools
}

func (h *handler) runDiagnostic(ctx context.Context, workspace, versionID, format string, refresh bool, run diagnosticRunner) (*sdkmcp.CallToolResult, any, error) {
	if refresh {
		if err := h.backend.InvalidateVersionCache(workspace, versionID); err != nil {
			return nil, nil, err
		}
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

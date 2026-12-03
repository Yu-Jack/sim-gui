package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

const defaultMCPLogMaxLineLength = 500

type logScanInput struct {
	Workspace     string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID     string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Query         string `json:"query" jsonschema:"Required case-insensitive keyword or error message to search for"`
	Scope         string `json:"scope,omitempty" jsonschema:"Log scope: all (default), nodes, or pods"`
	Node          string `json:"node,omitempty" jsonschema:"Optional node name filter for node logs"`
	Namespace     string `json:"namespace,omitempty" jsonschema:"Optional namespace filter for pod logs"`
	Pod           string `json:"pod,omitempty" jsonschema:"Optional case-insensitive substring filter on pod log path/filename"`
	MaxPerFile    int    `json:"maxPerFile,omitempty" jsonschema:"Maximum matching lines returned per file (default 15, max 50)"`
	MaxLineLength *int   `json:"maxLineLength,omitempty" jsonschema:"Optional max characters per matched line (default 500 to protect LLM context; pass 0 for full untruncated lines)"`
	Format        string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
}

type readLogTailInput struct {
	Workspace    string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID    string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Path         string `json:"path,omitempty" jsonschema:"Bundle-relative log path as returned by sim_diagnostics_logs (e.g. logs/<ns>/<pod>/<container>.log or nodes/<node>/logs/kubelet.log)"`
	Namespace    string `json:"namespace,omitempty" jsonschema:"Pod namespace (use with podName when path is omitted)"`
	PodName      string `json:"podName,omitempty" jsonschema:"Pod name (use with namespace when path is omitted)"`
	Container    string `json:"container,omitempty" jsonschema:"Optional container name for multi-container pods"`
	Node         string `json:"node,omitempty" jsonschema:"Node name (use with logFile when path is omitted, e.g. node-1)"`
	LogFile      string `json:"logFile,omitempty" jsonschema:"Node log file name (use with node, e.g. kubelet.log, kernel.log, containerd.log)"`
	AroundLine   int    `json:"aroundLine,omitempty" jsonschema:"1-based line number to inspect surrounding context (use with contextLines)"`
	ContextLines int    `json:"contextLines,omitempty" jsonschema:"Lines before and after aroundLine (default 25, max 150)"`
	StartLine    int    `json:"startLine,omitempty" jsonschema:"1-based inclusive start line for range reading (max 300 lines)"`
	EndLine      int    `json:"endLine,omitempty" jsonschema:"1-based inclusive end line for range reading (max 300 lines)"`
	TailLines    int    `json:"tailLines,omitempty" jsonschema:"Number of trailing lines when neither aroundLine nor startLine/endLine is set (default 100, max 300)"`
}

func (h *handler) registerLogTools(mcpServer *sdkmcp.Server) {
	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_logs",
		Description: "[Drill-down, read-only] Search extracted support bundle node logs (kernel, kubelet, rke2, containerd) and pod logs for a required keyword or error message, with node, namespace, and pod filters. Use when a report points to a component and you need its error lines; then read context with sim_read_log_tail.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in logScanInput) (*sdkmcp.CallToolResult, any, error) {
		version, err := h.backend.GetVersion(in.Workspace, in.VersionID)
		if err != nil {
			return nil, nil, err
		}
		maxLineLen := defaultMCPLogMaxLineLength
		if in.MaxLineLength != nil {
			maxLineLen = *in.MaxLineLength
		}
		report, err := diagnostics.RunLogScanner(*version, in.Workspace, diagnostics.LogScanOptions{
			Query:            in.Query,
			Scope:            in.Scope,
			Node:             in.Node,
			Namespace:        in.Namespace,
			Pod:              in.Pod,
			MaxPerFile:       in.MaxPerFile,
			MaxLineLength:    maxLineLen,
			ContainerExec:    h.backend.GetCodeServerExecutorContext(ctx),
			ContainerBaseDir: fmt.Sprintf("/home/coder/project/%s-%s", in.Workspace, in.VersionID),
		})
		if err != nil {
			return nil, nil, err
		}
		return formatDiagnosticResult(report, in.Format)
	})

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_read_log_tail",
		Description: "[Drill-down, read-only] Read trailing lines or a specific line range / context around a line (aroundLine + contextLines or startLine/endLine) from a bundle-relative path (returned by sim_diagnostics_logs), Pod log (namespace + podName), or Node log file (node + logFile).",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in readLogTailInput) (*sdkmcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		version, err := h.backend.GetVersion(wsName, verID)
		if err != nil {
			return nil, nil, err
		}
		var runtimeExec executor.Executor
		if version.Type == model.VersionTypeRuntime {
			runtimeExec, _ = h.backend.GetExecutorContext(ctx, wsName, verID)
		}
		res, err := diagnostics.ReadLogContent(*version, diagnostics.LogReadOptions{
			Path:             in.Path,
			Namespace:        in.Namespace,
			PodName:          in.PodName,
			Container:        in.Container,
			Node:             in.Node,
			LogFile:          in.LogFile,
			AroundLine:       in.AroundLine,
			ContextLines:     in.ContextLines,
			StartLine:        in.StartLine,
			EndLine:          in.EndLine,
			TailLines:        in.TailLines,
			RuntimeExec:      runtimeExec,
			ContainerExec:    h.backend.GetCodeServerExecutorContext(ctx),
			ContainerBaseDir: fmt.Sprintf("/home/coder/project/%s-%s", wsName, verID),
		})
		if err != nil {
			return nil, nil, err
		}
		return textToolResult(diagnostics.FormatLogContentMarkdown(wsName, verID, res)), nil, nil
	})
}

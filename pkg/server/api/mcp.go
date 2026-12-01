package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

const defaultMCPLogMaxLineLength = 500

type emptyInput struct{}

type workspaceVersionInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Format    string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
	Refresh   bool   `json:"refresh,omitempty" jsonschema:"If true, invalidate cached kubectl outputs for this version before running"`
}

type vmInspectorInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Namespace string `json:"namespace" jsonschema:"VirtualMachine namespace"`
	VMName    string `json:"vmName" jsonschema:"VirtualMachine name"`
	Format    string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
	Refresh   bool   `json:"refresh,omitempty" jsonschema:"If true, invalidate cached kubectl outputs for this version before running"`
}

type drainInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Node      string `json:"node,omitempty" jsonschema:"Optional node name to scope the drain check"`
	Format    string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
	Refresh   bool   `json:"refresh,omitempty" jsonschema:"If true, invalidate cached kubectl outputs for this version before running"`
}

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

type kubeconfigInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID,omitempty" jsonschema:"Optional version ID (e.g. v1). If omitted, exports merged kubeconfig for all running versions in the workspace."`
}

type resourceHistoryInput struct {
	Workspace    string `json:"workspace" jsonschema:"Workspace name (ID)"`
	ResourceType string `json:"resourceType" jsonschema:"Kubernetes resource type (e.g. virtualmachine, pod, node, setting, volume.longhorn.io)"`
	Name         string `json:"name" jsonschema:"Resource name"`
	Namespace    string `json:"namespace,omitempty" jsonschema:"Resource namespace (omit for cluster-scoped resources like node or setting)"`
	Section      string `json:"section,omitempty" jsonschema:"YAML section to return: all (default), spec, or status"`
	DiffOnly     bool   `json:"diffOnly,omitempty" jsonschema:"If true, omit full YAML blocks and return only unified diffs between consecutive versions"`
}

type liveMigrationInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Namespace string `json:"namespace" jsonschema:"Pod namespace"`
	PodName   string `json:"podName" jsonschema:"virt-launcher Pod name"`
}

type listResourcesInput struct {
	Workspace    string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID    string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	ResourceType string `json:"resourceType" jsonschema:"Kubernetes resource type (e.g. virtualmachines, pods, settings.harvesterhci.io, networkfilesystems.harvesterhci.io)"`
	Namespace    string `json:"namespace,omitempty" jsonschema:"Optional namespace; omit for cluster-scoped resources or all namespaces"`
	Keyword      string `json:"keyword,omitempty" jsonschema:"Optional case-insensitive substring filter on resource name"`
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

func (s *Server) newMCPHandler() http.Handler {
	mcpServer := mcp.NewServer(&mcp.Implementation{
		Name:    "sim-gui",
		Version: "0.1.0",
	}, nil)

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_list_workspaces",
		Description: "List all sim-gui workspaces and their support bundle / runtime cluster versions.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		workspaces, err := s.store.ListWorkspaces()
		if err != nil {
			return nil, nil, err
		}
		var b strings.Builder
		b.WriteString("# sim-gui Workspaces\n\n")
		if len(workspaces) == 0 {
			b.WriteString("No workspaces found.\n")
		} else {
			for _, ws := range workspaces {
				fmt.Fprintf(&b, "### Workspace `%s` (%s)\n", ws.Name, ws.DisplayName)
				if len(ws.Versions) == 0 {
					b.WriteString("- *(no versions)*\n\n")
					continue
				}
				for _, v := range ws.Versions {
					vType := string(v.Type)
					if vType == "" {
						vType = string(model.VersionTypeSupportBundle)
					}
					metaSuffix := ""
					if ctx := diagnostics.InspectBundleContext(v); ctx != nil && ctx.Metadata != nil {
						var metaParts []string
						if ctx.Metadata.BundleCreatedAt != "" {
							metaParts = append(metaParts, "collected="+ctx.Metadata.BundleCreatedAt)
						}
						if ctx.Metadata.KubernetesVersion != "" {
							metaParts = append(metaParts, "k8s="+ctx.Metadata.KubernetesVersion)
						}
						if ctx.Metadata.IssueDescription != "" {
							desc := strings.ReplaceAll(strings.TrimSpace(ctx.Metadata.IssueDescription), "\n", " ")
							if len(desc) > 120 {
								desc = desc[:120] + "..."
							}
							metaParts = append(metaParts, fmt.Sprintf("desc=%q", desc))
						}
						if len(metaParts) > 0 {
							metaSuffix = " | " + strings.Join(metaParts, ", ")
						}
					}
					statusParts := fmt.Sprintf("ready=%v", v.Ready)
					if vType == string(model.VersionTypeSupportBundle) {
						statusParts = fmt.Sprintf("ready=%v, running=%v", v.Ready, s.isVersionRunning(ws.Name, v))
					}
					fmt.Fprintf(&b, "- **`%s`** (%s, %s, %s)%s\n", v.ID, v.Name, vType, statusParts, metaSuffix)
				}
				b.WriteString("\n")
			}
		}
		return textToolResult(b.String()), nil, nil
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_list_vms",
		Description: "List namespaces containing VirtualMachines and their VM names for a workspace version.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		if in.Refresh {
			s.invalidateVersionCache(in.Workspace, in.VersionID)
		}
		if _, err := s.getVersion(in.Workspace, in.VersionID); err != nil {
			return nil, nil, err
		}
		exec, err := s.GetExecutorContext(ctx, in.Workspace, in.VersionID)
		if err != nil {
			return nil, nil, err
		}
		inv, err := diagnostics.ListVMInventory(exec)
		if err != nil {
			return nil, nil, err
		}
		raw, err := json.MarshalIndent(inv, "", "  ")
		if err != nil {
			return nil, nil, err
		}
		return textToolResult(string(raw)), nil, nil
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_overview",
		Description: "Run Cluster Health Overview triage covering nodes, unhealthy pods, Longhorn volumes, VMs, Harvester upgrades, warning events, and bundle namespace coverage.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunOverview)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_vm",
		Description: "Run VM 360° Inspector for a specific VirtualMachine linking VM, VMI, KubeVirt config, virt-launcher pods, migrations, PVC -> Longhorn Volume chain, Multus NADs, and events.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in vmInspectorInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunVMInspector(exec, version, wsName, strings.TrimSpace(in.Namespace), strings.TrimSpace(in.VMName))
		})
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_storage",
		Description: "Run Storage / Longhorn Diagnostics covering Longhorn nodes, disk utilization, volumes, failed/mismatched replicas with instanceManagerName, and unbound PVCs/PVs.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunStorageDiagnostics)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_upgrade",
		Description: "Run Harvester Upgrade Diagnostics covering Upgrade CRs, Upgrade V2 UpgradePlans, ManagedCharts non-ready resources, SUC plans, upgrade jobs, and bundle upgrade log files.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunUpgradeDiagnostics)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_network",
		Description: "Run Network / VLAN Diagnostics covering ClusterNetworks, VlanConfigs, VlanStatuses (including partial node coverage), and Multus NADs.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunNetworkDiagnostics)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_drain",
		Description: "Run Node Drain / Maintenance Blocker Diagnostics identifying cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs, active/stuck VMIMs, and un-evicted pods.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in drainInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunDrainDiagnostics(exec, version, wsName, strings.TrimSpace(in.Node))
		})
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_logs",
		Description: "Search extracted support bundle node logs (kernel, kubelet, rke2, containerd) and pod logs inside code-server for a required keyword or error message. Supports node, namespace, and pod filters.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in logScanInput) (*mcp.CallToolResult, any, error) {
		version, err := s.getVersion(in.Workspace, in.VersionID)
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
			ContainerExec:    s.getCodeServerExecutorContext(ctx),
			ContainerBaseDir: fmt.Sprintf("/home/coder/project/%s-%s", in.Workspace, in.VersionID),
		})
		if err != nil {
			return nil, nil, err
		}
		return formatMCPDiagnosticResult(report, in.Format)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_get_kubeconfig",
		Description: "Write the workspace (or single version) kubeconfig to a local file (~/.sim-gui/data/kubeconfigs/sim-<workspace>.kubeconfig) and return its path, available contexts, and kubectl/k9s usage commands without exposing raw credentials to the LLM context.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in kubeconfigInput) (*mcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		if wsName == "" {
			return nil, nil, fmt.Errorf("workspace is required")
		}

		data, contexts, err := s.buildWorkspaceKubeconfig(wsName, verID)
		if err != nil {
			return nil, nil, err
		}

		safeName := sanitizeFileToken(wsName)
		fileName := fmt.Sprintf("sim-%s.kubeconfig", safeName)
		if verID != "" {
			fileName = fmt.Sprintf("sim-%s-%s.kubeconfig", safeName, sanitizeFileToken(verID))
		}
		baseDir := filepath.Join(s.dataDir, "kubeconfigs")
		if s.dataDir == "" {
			baseDir = os.TempDir()
		}
		if err := os.MkdirAll(baseDir, 0o700); err != nil {
			return nil, nil, fmt.Errorf("failed to create kubeconfig dir: %w", err)
		}
		// Write via O_EXCL temp file + atomic rename to prevent symlink/permission races
		tmpFile, err := os.CreateTemp(baseDir, "sim-*.kubeconfig.tmp")
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create temp kubeconfig file: %w", err)
		}
		tmpPath := tmpFile.Name()
		if err := tmpFile.Chmod(0o600); err != nil {
			tmpFile.Close()
			os.Remove(tmpPath)
			return nil, nil, fmt.Errorf("failed to set kubeconfig permissions: %w", err)
		}
		if _, err := tmpFile.Write(data); err != nil {
			tmpFile.Close()
			os.Remove(tmpPath)
			return nil, nil, fmt.Errorf("failed to write kubeconfig file: %w", err)
		}
		tmpFile.Close()
		outPath := filepath.Join(baseDir, fileName)
		if err := os.Rename(tmpPath, outPath); err != nil {
			os.Remove(tmpPath)
			return nil, nil, fmt.Errorf("failed to finalize kubeconfig file: %w", err)
		}
		if absPath, err := filepath.Abs(outPath); err == nil {
			outPath = absPath
		}

		var b strings.Builder
		fmt.Fprintf(&b, "# Kubeconfig Ready for Workspace `%s`\n\n", wsName)
		fmt.Fprintf(&b, "- **File Path**: `%s`\n", outPath)
		fmt.Fprintf(&b, "- **Available Contexts (%d)**: `%s`\n\n", len(contexts), strings.Join(contexts, "`, `"))
		b.WriteString("## Usage\n\n```bash\n")
		fmt.Fprintf(&b, "export KUBECONFIG=%s\n", outPath)
		if len(contexts) > 0 {
			fmt.Fprintf(&b, "kubectl --context %s get nodes\n", contexts[0])
		}
		b.WriteString("```\n")
		return textToolResult(b.String()), nil, nil
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_resource_history",
		Description: "Fetch and compare a Kubernetes resource's YAML (full, spec, or status, with managedFields stripped) across all running versions of a workspace.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in resourceHistoryInput) (*mcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		resType := strings.TrimSpace(in.ResourceType)
		resName := strings.TrimSpace(in.Name)
		ns := strings.TrimSpace(in.Namespace)
		if wsName == "" || resType == "" || resName == "" {
			return nil, nil, fmt.Errorf("workspace, resourceType, and name are required")
		}

		resourceRef := fmt.Sprintf("%s/%s", resType, resName)
		if ns != "" {
			resourceRef = fmt.Sprintf("%s/%s/%s", ns, resType, resName)
		}

		results, err := s.collectResourceHistory(wsName, resourceRef)
		if err != nil {
			return nil, nil, err
		}

		section := strings.ToLower(strings.TrimSpace(in.Section))
		if section != "spec" && section != "status" {
			section = "all"
		}

		return textToolResult(formatResourceHistoryMarkdown(wsName, resourceRef, section, in.DiffOnly, results)), nil, nil
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_live_migration_check",
		Description: "Check live migration nodeSelector compatibility for a virt-launcher Pod against all cluster nodes, plus node-to-node KubeVirt label differences.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in liveMigrationInput) (*mcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		ns := strings.TrimSpace(in.Namespace)
		podName := strings.TrimSpace(in.PodName)
		if wsName == "" || verID == "" || ns == "" || podName == "" {
			return nil, nil, fmt.Errorf("workspace, versionID, namespace, and podName are required")
		}
		if _, err := s.getVersion(wsName, verID); err != nil {
			return nil, nil, err
		}
		res := s.checkLiveMigration(wsName, verID, ns, podName)
		if res.Error != "" {
			return nil, nil, fmt.Errorf("%s", res.Error)
		}
		return textToolResult(formatLiveMigrationMarkdown(wsName, verID, ns, res)), nil, nil
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_list_resources",
		Description: "Read-only list of Kubernetes resource names for any resourceType (including custom CRDs) in a workspace version.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listResourcesInput) (*mcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		resType := strings.TrimSpace(in.ResourceType)
		ns := strings.TrimSpace(in.Namespace)
		kw := strings.ToLower(strings.TrimSpace(in.Keyword))
		if wsName == "" || verID == "" || resType == "" {
			return nil, nil, fmt.Errorf("workspace, versionID, and resourceType are required")
		}
		if err := utils.ValidateK8sName("resourceType", resType); err != nil {
			return nil, nil, err
		}
		if ns != "" {
			if err := utils.ValidateK8sName("namespace", ns); err != nil {
				return nil, nil, err
			}
		}
		if _, err := s.getVersion(wsName, verID); err != nil {
			return nil, nil, err
		}
		exec, err := s.GetExecutorContext(ctx, wsName, verID)
		if err != nil {
			return nil, nil, err
		}

		var args []string
		if ns != "" {
			args = []string{"get", "-n", ns, "-o", "jsonpath={range .items[*]}{.metadata.name}{\"\\n\"}{end}", "--", resType}
		} else {
			args = []string{"get", "-A", "-o", "jsonpath={range .items[*]}{.metadata.namespace}{\"/\"}{.metadata.name}{\"\\n\"}{end}", "--", resType}
		}
		stdout, stderr, err := utils.ExecKubectl(exec, args...)
		if err != nil {
			return nil, nil, fmt.Errorf("kubectl get %s failed: %v %s", resType, err, strings.TrimSpace(stderr))
		}

		var items []string
		for _, line := range strings.Split(stdout, "\n") {
			item := strings.TrimSpace(strings.TrimPrefix(line, "/"))
			if item == "" {
				continue
			}
			if kw != "" && !strings.Contains(strings.ToLower(item), kw) {
				continue
			}
			items = append(items, item)
		}
		sort.Strings(items)

		var b strings.Builder
		fmt.Fprintf(&b, "# Resources: `%s` (%s / %s)\n\n", resType, wsName, verID)
		if ns != "" {
			fmt.Fprintf(&b, "- **Namespace**: `%s`\n", ns)
		}
		fmt.Fprintf(&b, "- **Count**: %d\n\n", len(items))
		for _, item := range items {
			fmt.Fprintf(&b, "- `%s`\n", item)
		}
		return textToolResult(b.String()), nil, nil
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_read_log_tail",
		Description: "Read trailing lines or a specific line range / context around a line (aroundLine + contextLines or startLine/endLine) from a bundle-relative path (returned by sim_diagnostics_logs), Pod log (namespace + podName), or Node log file (node + logFile).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in readLogTailInput) (*mcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		version, err := s.getVersion(wsName, verID)
		if err != nil {
			return nil, nil, err
		}
		var runtimeExec executor.Executor
		if version.Type == model.VersionTypeRuntime {
			runtimeExec, _ = s.GetExecutorContext(ctx, wsName, verID)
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
			ContainerExec:    s.getCodeServerExecutorContext(ctx),
			ContainerBaseDir: fmt.Sprintf("/home/coder/project/%s-%s", wsName, verID),
		})
		if err != nil {
			return nil, nil, err
		}
		return textToolResult(diagnostics.FormatLogContentMarkdown(wsName, verID, res)), nil, nil
	})

	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return mcpServer
	}, &mcp.StreamableHTTPOptions{
		Stateless: true,
	})
}

func (s *Server) runMCPDiagnostic(ctx context.Context, workspace, versionID, format string, refresh bool, run diagnosticRunner) (*mcp.CallToolResult, any, error) {
	if refresh {
		s.invalidateVersionCache(workspace, versionID)
	}
	version, err := s.getVersion(workspace, versionID)
	if err != nil {
		return nil, nil, err
	}
	exec, err := s.GetExecutorContext(ctx, workspace, versionID)
	if err != nil {
		return nil, nil, err
	}
	report, err := run(exec, *version, workspace)
	if err != nil {
		return nil, nil, err
	}
	return formatMCPDiagnosticResult(report, format)
}

func formatMCPDiagnosticResult(report *diagnostics.DiagnosticReport, format string) (*mcp.CallToolResult, any, error) {
	if strings.EqualFold(strings.TrimSpace(format), "json") {
		raw, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return nil, nil, err
		}
		return textToolResult(string(raw)), nil, nil
	}
	return textToolResult(diagnostics.FormatMarkdown(report)), nil, nil
}

func textToolResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text},
		},
	}
}

func sanitizeFileToken(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "workspace"
	}
	return b.String()
}

func extractCleanYAMLSection(rawYAML, section string) string {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(rawYAML), &doc); err != nil || doc == nil {
		return rawYAML
	}

	if section == "spec" {
		spec, ok := doc["spec"]
		if !ok {
			return "# (no spec field)\n"
		}
		out, err := yaml.Marshal(spec)
		if err != nil {
			return rawYAML
		}
		return string(out)
	}

	if section == "status" {
		status, ok := doc["status"]
		if !ok {
			return "# (no status field)\n"
		}
		out, err := yaml.Marshal(status)
		if err != nil {
			return rawYAML
		}
		return string(out)
	}

	// Default "all": strip noisy Kubernetes metadata fields
	if meta, ok := doc["metadata"].(map[string]any); ok {
		delete(meta, "managedFields")
		delete(meta, "resourceVersion")
		delete(meta, "uid")
		delete(meta, "generation")
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return rawYAML
	}
	return string(out)
}

func formatResourceHistoryMarkdown(workspace, resourceRef, section string, diffOnly bool, results []ResourceVersionResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Resource History: `%s`\n\n", resourceRef)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Section**: `%s` | **DiffOnly**: `%v`\n\n", workspace, section, diffOnly)

	cleaned := make([]string, len(results))
	for i, r := range results {
		if r.Status == "found" {
			cleaned[i] = extractCleanYAMLSection(r.Content, section)
		}
	}

	// Quick cross-version change summary
	b.WriteString("## Version Comparison Summary\n\n")
	var prevVer, prevContent string
	type versionDiff struct {
		fromVer string
		toVer   string
		diff    string
	}
	var diffs []versionDiff

	for i, r := range results {
		if r.Status != "found" {
			fmt.Fprintf(&b, "- **`%s`**: %s (%s)\n", r.VersionID, r.Status, strings.TrimSpace(r.Error))
			continue
		}
		if prevVer == "" {
			fmt.Fprintf(&b, "- **`%s`**: found (baseline)\n", r.VersionID)
		} else if cleaned[i] == prevContent {
			fmt.Fprintf(&b, "- **`%s`**: identical to `%s`\n", r.VersionID, prevVer)
		} else {
			fmt.Fprintf(&b, "- **`%s`**: **CHANGED** compared to `%s`\n", r.VersionID, prevVer)
			diffs = append(diffs, versionDiff{
				fromVer: prevVer,
				toVer:   r.VersionID,
				diff:    computeLineDiff(prevContent, cleaned[i]),
			})
		}
		prevVer = r.VersionID
		prevContent = cleaned[i]
	}

	// Always include compact unified diffs between consecutive changed versions
	if len(diffs) > 0 {
		b.WriteString("\n## Diffs Between Versions\n")
		for _, d := range diffs {
			fmt.Fprintf(&b, "\n### `%s` → `%s`\n\n```diff\n%s```\n", d.fromVer, d.toVer, d.diff)
		}
	}

	if diffOnly {
		return b.String()
	}

	// Emit YAML per version, deduplicating identical consecutive versions to save tokens
	prevVer = ""
	prevContent = ""
	for i, r := range results {
		if r.Status != "found" {
			continue
		}
		if prevVer != "" && cleaned[i] == prevContent {
			fmt.Fprintf(&b, "\n## Version `%s`\n\n*(Identical to `%s`)*\n", r.VersionID, prevVer)
			continue
		}
		fmt.Fprintf(&b, "\n## Version `%s` (`%s`)\n\n```yaml\n%s```\n", r.VersionID, section, cleaned[i])
		prevVer = r.VersionID
		prevContent = cleaned[i]
	}

	return b.String()
}

// computeLineDiff produces a concise unified-style line diff with 2 lines of context using LCS.
func computeLineDiff(oldText, newText string) string {
	a := strings.Split(strings.TrimRight(oldText, "\n"), "\n")
	b := strings.Split(strings.TrimRight(newText, "\n"), "\n")
	m, n := len(a), len(b)

	// Guard against huge inputs
	if m*n > 4_000_000 {
		return fmt.Sprintf("(diff skipped: input too large (%d vs %d lines); inspect full YAML)\n", m, n)
	}

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	type op struct {
		kind byte // ' ', '-', '+'
		line string
	}
	var ops []op
	i, j := 0, 0
	for i < m && j < n {
		if a[i] == b[j] {
			ops = append(ops, op{' ', a[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, op{'-', a[i]})
			i++
		} else {
			ops = append(ops, op{'+', b[j]})
			j++
		}
	}
	for ; i < m; i++ {
		ops = append(ops, op{'-', a[i]})
	}
	for ; j < n; j++ {
		ops = append(ops, op{'+', b[j]})
	}

	const ctxLines = 2
	include := make([]bool, len(ops))
	for idx, o := range ops {
		if o.kind != ' ' {
			start := idx - ctxLines
			if start < 0 {
				start = 0
			}
			end := idx + ctxLines
			if end >= len(ops) {
				end = len(ops) - 1
			}
			for k := start; k <= end; k++ {
				include[k] = true
			}
		}
	}

	var out strings.Builder
	skipping := false
	for idx, o := range ops {
		if !include[idx] {
			if !skipping && out.Len() > 0 {
				out.WriteString("...\n")
				skipping = true
			}
			continue
		}
		skipping = false
		fmt.Fprintf(&out, "%c %s\n", o.kind, o.line)
	}
	return out.String()
}

func formatLiveMigrationMarkdown(workspace, versionID, namespace string, res LiveMigrationCheckResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Live Migration Compatibility: `%s/%s`\n\n", namespace, res.PodName)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Version**: `%s`\n", workspace, versionID)
	fmt.Fprintf(&b, "- **Pod NodeSelector Labels**: %d\n\n", len(res.NodeSelector))

	b.WriteString("## Node Compatibility\n\n")
	b.WriteString("| Node | Compatible | Missing Labels |\n")
	b.WriteString("| --- | --- | --- |\n")
	for _, nr := range res.NodeResults {
		missingStr := "None"
		if len(nr.MissingLabels) > 0 {
			parts := make([]string, 0, len(nr.MissingLabels))
			for _, ml := range nr.MissingLabels {
				parts = append(parts, fmt.Sprintf("`%s=%s`", ml.Key, ml.Value))
			}
			missingStr = strings.Join(parts, ", ")
		}
		status := "Yes"
		if !nr.Matches {
			status = "**No**"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", nr.NodeName, status, missingStr)
	}

	if len(res.NodeToNodeCompatibilities) > 0 {
		b.WriteString("\n## Node-to-Node KubeVirt Label Gaps\n\n")
		for _, n2n := range res.NodeToNodeCompatibilities {
			parts := make([]string, 0, len(n2n.MissingLabels))
			for _, ml := range n2n.MissingLabels {
				parts = append(parts, fmt.Sprintf("`%s=%s`", ml.Key, ml.Value))
			}
			fmt.Fprintf(&b, "- **`%s` → `%s`**: target missing %d label(s): %s\n",
				n2n.SourceNode, n2n.TargetNode, len(n2n.MissingLabels), strings.Join(parts, ", "))
		}
	}

	return b.String()
}

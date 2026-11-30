package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

type emptyInput struct{}

type workspaceVersionInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Format    string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
}

type vmInspectorInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Namespace string `json:"namespace" jsonschema:"VirtualMachine namespace"`
	VMName    string `json:"vmName" jsonschema:"VirtualMachine name"`
	Format    string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
}

type drainInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Node      string `json:"node,omitempty" jsonschema:"Optional node name to scope the drain check"`
	Format    string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
}

type logScanInput struct {
	Workspace  string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID  string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Query      string `json:"query" jsonschema:"Required case-insensitive keyword or error message to search for"`
	Scope      string `json:"scope,omitempty" jsonschema:"Log scope: all (default), nodes, or pods"`
	Node       string `json:"node,omitempty" jsonschema:"Optional node name filter for node logs"`
	MaxPerFile int    `json:"maxPerFile,omitempty" jsonschema:"Maximum matching lines returned per file (default 15, max 50)"`
	Format     string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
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
				fmt.Fprintf(&b, "- **`%s`** (%s): ", ws.Name, ws.DisplayName)
				if len(ws.Versions) == 0 {
					b.WriteString("no versions\n")
					continue
				}
				parts := make([]string, 0, len(ws.Versions))
				for _, v := range ws.Versions {
					vType := string(v.Type)
					if vType == "" {
						vType = string(model.VersionTypeSupportBundle)
					}
					parts = append(parts, fmt.Sprintf("`%s` (%s, %s, ready=%v)", v.ID, v.Name, vType, v.Ready))
				}
				b.WriteString(strings.Join(parts, ", ") + "\n")
			}
		}
		return textToolResult(b.String()), nil, nil
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_list_vms",
		Description: "List namespaces containing VirtualMachines and their VM names for a workspace version.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		if _, err := s.getVersion(in.Workspace, in.VersionID); err != nil {
			return nil, nil, err
		}
		exec, err := s.GetExecutor(in.Workspace, in.VersionID)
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
	}, func(_ context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(in.Workspace, in.VersionID, in.Format, diagnostics.RunOverview)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_vm",
		Description: "Run VM 360° Inspector for a specific VirtualMachine linking VM, VMI, KubeVirt config, virt-launcher pods, migrations, PVC -> Longhorn Volume chain, Multus NADs, and events.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in vmInspectorInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(in.Workspace, in.VersionID, in.Format, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunVMInspector(exec, version, wsName, strings.TrimSpace(in.Namespace), strings.TrimSpace(in.VMName))
		})
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_storage",
		Description: "Run Storage / Longhorn Diagnostics covering Longhorn nodes, disk utilization, volumes, failed/mismatched replicas with instanceManagerName, and unbound PVCs/PVs.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(in.Workspace, in.VersionID, in.Format, diagnostics.RunStorageDiagnostics)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_upgrade",
		Description: "Run Harvester Upgrade Diagnostics covering Upgrade CRs, Upgrade V2 UpgradePlans, ManagedCharts non-ready resources, SUC plans, upgrade jobs, and bundle upgrade log files.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(in.Workspace, in.VersionID, in.Format, diagnostics.RunUpgradeDiagnostics)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_network",
		Description: "Run Network / VLAN Diagnostics covering ClusterNetworks, VlanConfigs, VlanStatuses (including partial node coverage), and Multus NADs.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in workspaceVersionInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(in.Workspace, in.VersionID, in.Format, diagnostics.RunNetworkDiagnostics)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_drain",
		Description: "Run Node Drain / Maintenance Blocker Diagnostics identifying cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs, active/stuck VMIMs, and un-evicted pods.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in drainInput) (*mcp.CallToolResult, any, error) {
		return s.runMCPDiagnostic(in.Workspace, in.VersionID, in.Format, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunDrainDiagnostics(exec, version, wsName, strings.TrimSpace(in.Node))
		})
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_diagnostics_logs",
		Description: "Search extracted support bundle node logs (kernel, kubelet, rke2, containerd) and pod logs inside code-server for a required keyword or error message.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in logScanInput) (*mcp.CallToolResult, any, error) {
		version, err := s.getVersion(in.Workspace, in.VersionID)
		if err != nil {
			return nil, nil, err
		}
		report, err := diagnostics.RunLogScanner(*version, in.Workspace, diagnostics.LogScanOptions{
			Query:            in.Query,
			Scope:            in.Scope,
			Node:             in.Node,
			MaxPerFile:       in.MaxPerFile,
			ContainerExec:    s.getCodeServerExecutor(),
			ContainerBaseDir: fmt.Sprintf("/home/coder/project/%s-%s", in.Workspace, in.VersionID),
		})
		if err != nil {
			return nil, nil, err
		}
		return formatMCPDiagnosticResult(report, in.Format)
	})

	mcp.AddTool(mcpServer, &mcp.Tool{
		Name:        "sim_get_kubeconfig",
		Description: "Write the workspace (or single version) kubeconfig to a local temp file (/tmp/sim-<workspace>.kubeconfig) and return its path, available contexts, and kubectl/k9s usage commands without exposing raw credentials to the LLM context.",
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
		outPath := filepath.Join(os.TempDir(), fileName)
		if err := os.WriteFile(outPath, data, 0o600); err != nil {
			return nil, nil, fmt.Errorf("failed to write kubeconfig file: %w", err)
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

		return textToolResult(formatResourceHistoryMarkdown(wsName, resourceRef, section, results)), nil, nil
	})

	return mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return mcpServer
	}, &mcp.StreamableHTTPOptions{
		Stateless: true,
	})
}

func (s *Server) runMCPDiagnostic(workspace, versionID, format string, run diagnosticRunner) (*mcp.CallToolResult, any, error) {
	version, err := s.getVersion(workspace, versionID)
	if err != nil {
		return nil, nil, err
	}
	exec, err := s.GetExecutor(workspace, versionID)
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

func formatResourceHistoryMarkdown(workspace, resourceRef, section string, results []ResourceVersionResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Resource History: `%s`\n\n", resourceRef)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Section**: `%s`\n\n", workspace, section)

	cleaned := make([]string, len(results))
	for i, r := range results {
		if r.Status == "found" {
			cleaned[i] = extractCleanYAMLSection(r.Content, section)
		}
	}

	// Quick cross-version change summary
	b.WriteString("## Version Comparison Summary\n\n")
	var prevVer, prevContent string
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
		}
		prevVer = r.VersionID
		prevContent = cleaned[i]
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

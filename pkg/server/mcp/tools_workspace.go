package mcp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

type emptyInput struct{}

type importBundlesInput struct {
	Paths     []string `json:"paths" jsonschema:"One or more file or directory paths on the server, or on the client when using the local MCP bridge (.zip support bundles, split parts, or .kubeconfig/.yaml files). Split parts are grouped automatically and bundles are ordered chronologically into v1, v2, v3."`
	Workspace string   `json:"workspace" jsonschema:"Required existing workspace name. New versions are appended."`
	AutoStart *bool    `json:"autoStart,omitempty" jsonschema:"Automatically start simulator containers after importing (default: true)."`
	WaitReady bool     `json:"waitReady,omitempty" jsonschema:"If true and autoStart is enabled, block until each simulator finishes loading resources."`
}

type startVersionInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	WaitReady bool   `json:"waitReady,omitempty" jsonschema:"If true, wait until the simulator finishes loading all resources before returning."`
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
	LabelPrefix  string `json:"labelPrefix,omitempty" jsonschema:"Optional comma-separated label key prefixes (e.g. cpu-model.node.kubevirt.io/,cpu-feature.node.kubevirt.io/). Returns only added/removed/changed metadata.labels with these prefixes between consecutive versions instead of YAML; section and diffOnly are ignored"`
}

type liveMigrationInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Namespace string `json:"namespace" jsonschema:"Namespace of the VirtualMachine or Pod"`
	VMName    string `json:"vmName,omitempty" jsonschema:"VirtualMachine name; checks all of its virt-launcher Pods and lists its VMIM history. Provide either vmName or podName"`
	PodName   string `json:"podName,omitempty" jsonschema:"virt-launcher Pod name; checks only this Pod. Provide either vmName or podName"`
}

type listResourcesInput struct {
	Workspace    string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID    string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	ResourceType string `json:"resourceType" jsonschema:"Kubernetes resource type (e.g. virtualmachines, pods, settings.harvesterhci.io, networkfilesystems.harvesterhci.io)"`
	Namespace    string `json:"namespace,omitempty" jsonschema:"Optional namespace; omit for cluster-scoped resources or all namespaces"`
	Keyword      string `json:"keyword,omitempty" jsonschema:"Optional case-insensitive substring filter on resource name"`
}

func (h *handler) registerWorkspaceTools(registry *toolRegistry) {
	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_list_workspaces",
		Description: "[Setup, read-only] Start here: list all sim-gui workspaces and their support bundle / runtime cluster versions with running/ready state. Use the workspace and version IDs from this list in every other sim_* tool.",
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest, _ emptyInput) (*sdkmcp.CallToolResult, any, error) {
		workspaces, err := h.backend.ListWorkspaces()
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
						statusParts = fmt.Sprintf("ready=%v, running=%v", v.Ready, h.backend.IsVersionRunning(ws.Name, v))
					}
					fmt.Fprintf(&b, "- **`%s`** (%s, %s, %s)%s\n", v.ID, v.Name, vType, statusParts, metaSuffix)
				}
				b.WriteString("\n")
			}
		}
		return textToolResult(b.String()), nil, nil
	})

	addTool(registry, false, &sdkmcp.Tool{
		Name:        "sim_import_bundles",
		Description: "[Setup, writes] Import Harvester support bundles or kubeconfigs into an existing workspace from paths on the server. For files on a remote MCP client's computer, use sim-cli mcp-bridge. Groups split parts, sorts bundles chronologically, appends versions, and starts simulators by default.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in importBundlesInput) (*sdkmcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		if wsName == "" {
			return nil, nil, fmt.Errorf("workspace is required")
		}
		workspaces, err := h.backend.ListWorkspaces()
		if err != nil {
			return nil, nil, err
		}
		found := false
		for _, ws := range workspaces {
			if ws.Name == wsName {
				found = true
				break
			}
		}
		if !found {
			return nil, nil, fmt.Errorf("workspace %q does not exist", wsName)
		}
		res, err := h.backend.ImportBundles(ctx, service.ImportBundlesRequest{
			Paths:           in.Paths,
			Workspace:       wsName,
			AutoStart:       in.AutoStart,
			WaitReady:       in.WaitReady,
			RequireExisting: true,
		})
		if err != nil {
			return nil, nil, err
		}

		return textToolResult(FormatImportResult(res)), nil, nil
	})

	addTool(registry, false, &sdkmcp.Tool{
		Name:        "sim_start_version",
		Description: "[Setup, writes] Start the simulator container for a specific workspace version (optionally waiting until resources finish loading). Use when sim_list_workspaces shows the version is not running.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in startVersionInput) (*sdkmcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		if wsName == "" || verID == "" {
			return nil, nil, fmt.Errorf("workspace and versionID are required")
		}
		if err := h.backend.StartVersionSimulator(ctx, wsName, verID, in.WaitReady); err != nil {
			return nil, nil, err
		}
		state := "starting (loading resources in background)"
		if in.WaitReady {
			state = "ready"
		}
		return textToolResult(fmt.Sprintf("Simulator for `%s/%s` is %s.", wsName, verID, state)), nil, nil
	})

	addTool(registry, false, &sdkmcp.Tool{
		Name:        "sim_get_kubeconfig",
		Description: "[Setup, read-only] Write the workspace (or single version) kubeconfig to a file under the sim-gui server data directory and return its server-side path, available contexts, and kubectl/k9s usage commands without exposing raw credentials to the LLM context. In Kubernetes the file is inside the server Pod; use the REST kubeconfig download for a client machine. For lookups prefer sim_get.",
	}, func(_ context.Context, _ *sdkmcp.CallToolRequest, in kubeconfigInput) (*sdkmcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		if wsName == "" {
			return nil, nil, fmt.Errorf("workspace is required")
		}

		data, contexts, err := h.backend.BuildWorkspaceKubeconfig(wsName, verID)
		if err != nil {
			return nil, nil, err
		}

		safeName := sanitizeFileToken(wsName)
		fileName := fmt.Sprintf("sim-%s.kubeconfig", safeName)
		if verID != "" {
			fileName = fmt.Sprintf("sim-%s-%s.kubeconfig", safeName, sanitizeFileToken(verID))
		}
		baseDir := filepath.Join(h.backend.GetDataDir(), "kubeconfigs")
		if h.backend.GetDataDir() == "" {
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

	addTool(registry, false, &sdkmcp.Tool{
		Name:        "sim_resource_history",
		Description: "[Drill-down, read-only] Compare one Kubernetes resource's YAML (full, spec, or status, with managedFields stripped) across all running versions of a workspace. Use labelPrefix to get only the label differences (e.g. node cpu-model / cpu-feature labels that disappeared after an upgrade) instead of full YAML. Use after a report or sim_diagnostics_overview_compare points to a resource that changed between versions.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in resourceHistoryInput) (*sdkmcp.CallToolResult, any, error) {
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

		var prefixes []string
		if lp := strings.TrimSpace(in.LabelPrefix); lp != "" {
			var err error
			if prefixes, err = service.ParseLabelPrefixes(lp); err != nil {
				return nil, nil, err
			}
		}

		results, err := h.backend.CollectResourceHistory(ctx, wsName, resourceRef)
		if err != nil {
			return nil, nil, err
		}
		if len(prefixes) > 0 {
			return textToolResult(formatResourceLabelHistoryMarkdown(wsName, resourceRef, prefixes, results)), nil, nil
		}

		section := strings.ToLower(strings.TrimSpace(in.Section))
		if section != "spec" && section != "status" {
			section = "all"
		}

		return textToolResult(formatResourceHistoryMarkdown(wsName, resourceRef, section, in.DiffOnly, results)), nil, nil
	})

	addTool(registry, false, &sdkmcp.Tool{
		Name:        "sim_live_migration_check",
		Description: "[Diagnose] Use for Pending / FailedScheduling / ErrorUnschedulable virt-launcher Pods and failed live migrations: checks which nodes a virt-launcher Pod can be scheduled or migrated to by evaluating nodeSelector, required node affinity (matchExpressions), taints, and cordon state against every node (including constraints blocking all nodes), plus node-to-node KubeVirt label differences. Pass vmName (checks every virt-launcher Pod of the VM and shows its VMIM history) or podName (a single virt-launcher Pod).",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in liveMigrationInput) (*sdkmcp.CallToolResult, any, error) {
		wsName := strings.TrimSpace(in.Workspace)
		verID := strings.TrimSpace(in.VersionID)
		ns := strings.TrimSpace(in.Namespace)
		vmName := strings.TrimSpace(in.VMName)
		podName := strings.TrimSpace(in.PodName)
		if wsName == "" || verID == "" || ns == "" || (vmName == "" && podName == "") {
			return nil, nil, fmt.Errorf("workspace, versionID, namespace, and either vmName or podName are required")
		}
		if _, err := h.backend.GetVersion(wsName, verID); err != nil {
			return nil, nil, err
		}

		if vmName == "" {
			res := h.backend.CheckLiveMigration(ctx, wsName, verID, ns, podName)
			if res.Error != "" {
				return nil, nil, fmt.Errorf("%s", res.Error)
			}
			return textToolResult(formatLiveMigrationMarkdown(wsName, verID, ns, res)), nil, nil
		}

		if err := utils.ValidateK8sName("vmName", vmName); err != nil {
			return nil, nil, err
		}
		vmPods := h.backend.GetVMPods(ctx, wsName, verID, ns, vmName)
		if vmPods.Error != "" {
			return nil, nil, fmt.Errorf("%s", vmPods.Error)
		}
		results := make([]service.LiveMigrationCheckResult, 0, len(vmPods.Pods))
		for _, p := range vmPods.Pods {
			res := h.backend.CheckLiveMigration(ctx, wsName, verID, ns, p.Name)
			if res.PodName == "" {
				res.PodName = p.Name
			}
			results = append(results, res)
		}
		return textToolResult(formatVMLiveMigrationMarkdown(wsName, verID, ns, vmPods, results)), nil, nil
	})

	addTool(registry, false, &sdkmcp.Tool{
		Name:        "sim_list_resources",
		Description: "[Drill-down, read-only] List Kubernetes resource names for any resourceType (including custom CRDs) in a workspace version. Use only to find exact object names after a diagnostics report points to a resource kind; do not use for initial triage.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in listResourcesInput) (*sdkmcp.CallToolResult, any, error) {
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
		if _, err := h.backend.GetVersion(wsName, verID); err != nil {
			return nil, nil, err
		}
		exec, err := h.backend.GetExecutorContext(ctx, wsName, verID)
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
}

// FormatImportResult formats a bundle import consistently for MCP clients.
func FormatImportResult(res *service.ImportBundlesResult) string {
	var b strings.Builder
	action := "Appended to existing"
	if res.CreatedWorkspace {
		action = "Created"
	}
	fmt.Fprintf(&b, "# Import Complete\n\n- **Workspace**: `%s` (%s)\n- **Imported Versions**: %d\n\n", res.Workspace, action, len(res.Versions))
	b.WriteString("| Version | Type | Bundle | Timestamp | Parts | Simulator |\n")
	b.WriteString("|---|---|---|---|---|---|\n")
	for _, v := range res.Versions {
		ts := v.Timestamp
		if ts == "" {
			ts = "-"
		} else if v.TimestampSource != "" {
			ts = fmt.Sprintf("%s (%s)", ts, v.TimestampSource)
		}
		simStatus := "not started"
		if v.StartError != "" {
			simStatus = "start error: " + v.StartError
		} else if v.WaitError != "" {
			simStatus = "start accepted; readiness unconfirmed: " + v.WaitError
		} else if v.Ready {
			simStatus = "ready"
		} else if v.Started {
			simStatus = "starting"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | %s | %d | %s |\n", v.VersionID, v.Type, v.BundleName, ts, len(v.SourceFiles), simStatus)
	}
	return b.String()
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

package mcp

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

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

type overviewCompareInput struct {
	Workspace  string   `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionIDs []string `json:"versionIDs,omitempty" jsonschema:"Optional version IDs to compare in order (e.g. [v1, v2, v3]). Omit to compare every running version of the workspace"`
	Refresh    bool     `json:"refresh,omitempty" jsonschema:"If true, invalidate cached kubectl outputs for these versions before running"`
}

type drainInput struct {
	Workspace string `json:"workspace" jsonschema:"Workspace name (ID)"`
	VersionID string `json:"versionID" jsonschema:"Version ID (e.g. v1, v2)"`
	Node      string `json:"node,omitempty" jsonschema:"Optional node name to scope the drain check"`
	Format    string `json:"format,omitempty" jsonschema:"Output format: markdown (default) or json"`
	Refresh   bool   `json:"refresh,omitempty" jsonschema:"If true, invalidate cached kubectl outputs for this version before running"`
}

func (h *handler) registerDiagnosticTools(registry *toolRegistry) {
	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_list_vms",
		Description: "[Drill-down, read-only] List namespaces containing VirtualMachines and their VM names for a workspace version. Use to find the namespace/vmName for sim_diagnostics_vm or sim_live_migration_check.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		if in.Refresh {
			if err := h.backend.InvalidateVersionCache(in.Workspace, in.VersionID); err != nil {
				return nil, nil, err
			}
		}
		if _, err := h.backend.GetVersion(in.Workspace, in.VersionID); err != nil {
			return nil, nil, err
		}
		exec, err := h.backend.GetExecutorContext(ctx, in.Workspace, in.VersionID)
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

	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_diagnostics_overview",
		Description: "[Triage] Call first for any version: Cluster Health Overview covering nodes (OS image, kernel), unhealthy pods (with last restart time), Longhorn volumes, VMs (including Stopped VMs whose runStrategy expects them to run), default CPU model support across nodes, Harvester upgrades, warning events (simulator artifacts excluded), and bundle namespace coverage. Use its findings to pick a [Diagnose] tool; do not start with [Drill-down] tools.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunOverview)
	})

	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_diagnostics_overview_compare",
		Description: "[Triage] Use instead of calling sim_diagnostics_overview once per version when a workspace holds several bundles of the same cluster (e.g. pre/mid/post upgrade): runs overview on every running version (or versionIDs) and returns a side-by-side summary table, adjacent-version finding statuses (new, changed, ongoing, not observed, cannot compare, confirmed resolved), and nodes whose status, kubelet, OS image, or kernel changed. Failed versions are not skipped when comparing; confirmed resolved requires sufficient coverage and affirmative recovery evidence. Markdown only; use sim_diagnostics_overview for one version's full report.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in overviewCompareInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runOverviewCompare(ctx, in)
	})

	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_diagnostics_vm",
		Description: "[Diagnose] Use when a specific VM will not start, is Pending/ErrorUnschedulable, is stuck migrating, or has disk/network problems: VM 360° Inspector linking VM, VMI, KubeVirt config, virt-launcher pods (with per-node scheduling analysis for Pending unscheduled pods), migrations, PVC -> Longhorn Volume chain, Multus NADs, and events. Find namespace/vmName with sim_list_vms or overview findings.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in vmInspectorInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunVMInspector(exec, version, wsName, strings.TrimSpace(in.Namespace), strings.TrimSpace(in.VMName))
		})
	})

	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_diagnostics_storage",
		Description: "[Diagnose] Use when overview reports degraded/faulted Longhorn volumes, PVC/PV problems, or disk pressure: Storage / Longhorn Diagnostics covering Longhorn nodes, disk utilization, volumes, failed/mismatched replicas with instanceManagerName, and unbound PVCs/PVs.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunStorageDiagnostics)
	})

	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_diagnostics_upgrade",
		Description: "[Diagnose] Use when a Harvester upgrade is stuck, failed, or recently ran: Upgrade Diagnostics covering Upgrade CRs, Upgrade V2 UpgradePlans, ManagedCharts non-ready resources, SUC plans, upgrade jobs, and bundle upgrade log files.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunUpgradeDiagnostics)
	})

	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_diagnostics_network",
		Description: "[Diagnose] Use when VMs lose connectivity or VLAN / Multus networks misbehave: Network / VLAN Diagnostics covering ClusterNetworks, VlanConfigs, VlanStatuses (including partial node coverage), and Multus NADs.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunNetworkDiagnostics)
	})

	addTool(registry, true, &sdkmcp.Tool{
		Name:        "sim_diagnostics_drain",
		Description: "[Diagnose] Use when a node is stuck entering maintenance mode or a drain hangs (including during upgrades): identifies cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs, active/stuck VMIMs, and un-evicted pods.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in drainInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunDrainDiagnostics(exec, version, wsName, strings.TrimSpace(in.Node))
		})
	})
}

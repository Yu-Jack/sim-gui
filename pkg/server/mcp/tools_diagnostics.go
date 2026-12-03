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

func (h *handler) registerDiagnosticTools(mcpServer *sdkmcp.Server) {
	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_list_vms",
		Description: "List namespaces containing VirtualMachines and their VM names for a workspace version.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		if in.Refresh {
			h.backend.InvalidateVersionCache(in.Workspace, in.VersionID)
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

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_overview",
		Description: "Run Cluster Health Overview triage covering nodes, unhealthy pods, Longhorn volumes, VMs, Harvester upgrades, warning events, and bundle namespace coverage.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunOverview)
	})

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_overview_compare",
		Description: "Run Cluster Health Overview on several versions of a workspace in one call (default: every running version, e.g. pre/mid/post upgrade bundles) and return only a side-by-side summary table, finding changes between consecutive versions (new/changed/resolved), and nodes whose status, kubelet, OS image, or kernel changed. Markdown only; use sim_diagnostics_overview for one version's full report.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in overviewCompareInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runOverviewCompare(ctx, in)
	})

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_vm",
		Description: "Run VM 360° Inspector for a specific VirtualMachine linking VM, VMI, KubeVirt config, virt-launcher pods (with per-node scheduling analysis for Pending unscheduled pods), migrations, PVC -> Longhorn Volume chain, Multus NADs, and events.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in vmInspectorInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunVMInspector(exec, version, wsName, strings.TrimSpace(in.Namespace), strings.TrimSpace(in.VMName))
		})
	})

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_storage",
		Description: "Run Storage / Longhorn Diagnostics covering Longhorn nodes, disk utilization, volumes, failed/mismatched replicas with instanceManagerName, and unbound PVCs/PVs.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunStorageDiagnostics)
	})

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_upgrade",
		Description: "Run Harvester Upgrade Diagnostics covering Upgrade CRs, Upgrade V2 UpgradePlans, ManagedCharts non-ready resources, SUC plans, upgrade jobs, and bundle upgrade log files.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunUpgradeDiagnostics)
	})

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_network",
		Description: "Run Network / VLAN Diagnostics covering ClusterNetworks, VlanConfigs, VlanStatuses (including partial node coverage), and Multus NADs.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in workspaceVersionInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, diagnostics.RunNetworkDiagnostics)
	})

	sdkmcp.AddTool(mcpServer, &sdkmcp.Tool{
		Name:        "sim_diagnostics_drain",
		Description: "Run Node Drain / Maintenance Blocker Diagnostics identifying cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs, active/stuck VMIMs, and un-evicted pods.",
	}, func(ctx context.Context, _ *sdkmcp.CallToolRequest, in drainInput) (*sdkmcp.CallToolResult, any, error) {
		return h.runDiagnostic(ctx, in.Workspace, in.VersionID, in.Format, in.Refresh, func(exec executor.Executor, version model.Version, wsName string) (*diagnostics.DiagnosticReport, error) {
			return diagnostics.RunDrainDiagnostics(exec, version, wsName, strings.TrimSpace(in.Node))
		})
	})
}

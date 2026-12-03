---
name: sim-gui-harvester-triage
description: "Triage Harvester support bundles and runtime clusters via sim-gui MCP tools (with automatic REST API curl fallback), then hand off deep root-cause analysis to harvester-support skills."
---

# Harvester Support Bundle Triage Workflow (via sim-gui)

Use this skill whenever investigating a Harvester support bundle or live cluster loaded in `sim-gui` (`http://localhost:8080`).

## Access Mode: MCP First, `curl` Fallback

1. **Preferred (MCP)**: If the `sim-gui` MCP server (`http://localhost:8080/mcp`) is connected, call the `sim_*` tools directly (`sim_list_workspaces`, `sim_import_bundles`, `sim_start_version`, `sim_list_vms`, `sim_list_resources`, `sim_diagnostics_overview`, `sim_diagnostics_vm`, `sim_diagnostics_storage`, `sim_diagnostics_upgrade`, `sim_diagnostics_network`, `sim_diagnostics_drain`, `sim_live_migration_check`, `sim_diagnostics_logs`, `sim_read_log_tail`, `sim_resource_history`, `sim_get_kubeconfig`).
2. **Fallback (`curl`)**: If `sim_*` MCP tools are not available in this session, call the equivalent REST endpoints with `?format=markdown`:
   - List workspaces: `curl -s "http://localhost:8080/api/workspaces"`
   - Import local bundles (auto-groups `.zip.001`/`.zip.aa`, sorts chronologically into `v1/v2/v3`, auto-starts): `curl -s -X POST "http://localhost:8080/api/workspaces/import" -H "Content-Type: application/json" -d '{"paths":["/path/to/supportbundle.zip"]}'`
   - Export merged kubeconfig: `curl -s -o /tmp/sim-<ws>.kubeconfig "http://localhost:8080/api/workspaces/<ws>/kubeconfig"`
   - Resource history across versions: `curl -s -X POST "http://localhost:8080/api/workspaces/<ws>/resource-history" -H "Content-Type: application/json" -d '{"resource":"<ns>/<type>/<name>"}'`
   - List VMs: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/vms"`
   - Overview: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/overview?format=markdown"`
   - VM 360°: `curl -sG "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/vm" --data-urlencode "namespace=<ns>" --data-urlencode "vmName=<vm>" --data-urlencode "format=markdown"`
   - Storage: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/storage?format=markdown"`
   - Upgrade: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/upgrade?format=markdown"`
   - Network: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/network?format=markdown"`
   - Drain Blockers: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/drain?format=markdown"`
   - Log Scanner (`query` is required): `curl -sG "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/logs" --data-urlencode "query=<keyword>" --data-urlencode "scope=all" --data-urlencode "format=markdown"`

> Always use `curl -sG --data-urlencode` for `query`, `namespace`, and `vmName` in fallback mode to avoid shell/URL encoding bugs.

## Step-by-Step Triage Funnel

1. **Identify Workspace & Version**
   - Call `sim_list_workspaces` (or `GET /api/workspaces`) to confirm the exact `workspace` name and `versionID`.
2. **Start with Cluster Health Overview**
   - Call `sim_diagnostics_overview` first.
   - Check:
     - Overall status, Harvester/K8s versions, and **Collected vs Uncollected Namespaces** (do not treat resources in uncollected namespaces as missing on the real cluster).
     - Critical/Warning findings across Nodes, Pods, Longhorn Volumes, VMs, Upgrades, and Warning Events.
3. **Drill Down Based on Findings**
   - **VM / Live Migration issue**: Call `sim_list_vms` → `sim_diagnostics_vm` for the affected VM. Check `evictionStrategy`, `kubeVirtConfig.cpuModel`, PVC → Longhorn Volume health, and Multus NAD status.
   - **Storage / Longhorn issue**: Call `sim_diagnostics_storage`. Note any full/unschedulable disks, faulted/degraded volumes, and failed/mismatched replicas along with their `instanceManagerName`.
   - **Node stuck in Maintenance Mode / Drain**: Call `sim_diagnostics_drain`. Check potential last-replica VM risks, zero-disruption PDBs and their matching nodes, active VMIMs, and un-evicted pods. A risk is not a confirmed blocker; verify replica health and eviction events, and heed incomplete-check reasons and uncollected namespaces.
   - **Upgrade failure / stuck**: Call `sim_diagnostics_upgrade`. Inspect V1 Upgrade CR node stages, V2 `UpgradePlan` phase, `ManagedChart` `nonReadyResources`, and failed upgrade Jobs.
   - **Network / VLAN issue**: Call `sim_diagnostics_network`. Check NotReady `VlanStatus` and partial ClusterNetwork node coverage.
4. **Compare a Resource Across Versions or Drop Into `kubectl`**
   - Use `sim_list_resources` to discover names for any CRD (e.g. `settings.harvesterhci.io`, `networkfilesystems.harvesterhci.io`).
   - Use `sim_resource_history` (with `section: "spec"` / `"status"` and `diffOnly: true`) to get compact unified diffs across `v1`, `v2`, `v3`.
   - Use `sim_live_migration_check` for exact `virt-launcher` Pod `nodeSelector` vs Node label compatibility gaps.
   - For arbitrary ad-hoc `kubectl` queries or running `harvester-support` playbooks, call `sim_get_kubeconfig` to write `/tmp/sim-<workspace>.kubeconfig` and get available `--context` names, then run `kubectl --kubeconfig ... --context ...`.
5. **Search or Tail Raw Node & Pod Logs**
   - Call `sim_diagnostics_logs` with a targeted `query` to search across all node/pod logs, or `sim_read_log_tail` to read the trailing N lines of a specific Pod or Node log file (e.g. `kubelet.log`, `instance-manager-*`).
   - If the response indicates the bundle is not yet extracted, ask the user to open **Node Explorer** once for that version (which extracts `nodes/*.zip` into `sim-cli-code-server`).
5. **Deep Root-Cause Hand-Off**
   - Once the failing component is isolated, combine these structured findings with `harvester/harvester-support` playbooks (`harvester-vm-failure`, `harvester-longhorn-failure`, `harvester-maintenance-mode-failure`, `harvester-upgrade-failures`, `harvester-upgrade-v2-failures`, `harvester-managedchart-failure`, `harvester-raw-bundle`) to form the root-cause analysis and remediation steps.

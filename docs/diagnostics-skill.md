# sim-gui Diagnostics API, MCP Server & AI Skill Integration

`sim-gui` exposes both a **Streamable HTTP MCP server (`/mcp`)** and a **RESTful Diagnostics API (`/api/...`)** designed to work alongside troubleshooting Skills (such as `.claude/skills/sim-gui-harvester-triage/SKILL.md` and [harvester/harvester-support](https://github.com/harvester/harvester-support)).

Instead of having an AI agent run 10–15 sequential `kubectl` commands and parse noisy YAML, the agent calls `sim-gui` via MCP (or falls back to `curl`) for fast, denoised triage and then drills into specific resources or raw logs.

## Option 1: MCP Server (Recommended)

While `sim-gui` is running on `http://localhost:8080`, connect any MCP-compatible client (VS Code Copilot, Claude Code, Cursor, Gemini CLI) to:

```text
http://localhost:8080/mcp
```

Example `.vscode/mcp.json`:
```json
{
  "servers": {
    "sim-gui": {
      "type": "http",
      "url": "http://localhost:8080/mcp"
    }
  }
}
```

Available MCP tools (14 read-only tools):
- `sim_list_workspaces` (includes bundle collection time and description)
- `sim_list_vms`
- `sim_list_resources`
- `sim_diagnostics_overview`
- `sim_diagnostics_vm`
- `sim_diagnostics_storage`
- `sim_diagnostics_upgrade`
- `sim_diagnostics_network`
- `sim_diagnostics_drain`
- `sim_live_migration_check`
- `sim_diagnostics_logs`
- `sim_read_log_tail`
- `sim_resource_history` (supports `section` and `diffOnly` unified diffs)
- `sim_get_kubeconfig`

## Option 2: REST API (`curl` Fallback)

### 1. Discover Available Diagnostic Modules
```bash
curl -s http://localhost:8080/api/diagnostics/schema
```
Returns the available/planned modules, parameters, supported formats (`json`, `markdown`), and recommended workflow.

### 2. List Workspaces & Versions
```bash
curl -s http://localhost:8080/api/workspaces
```

### 3. Cluster Health Overview (Triage)
JSON (structured data + findings + `bundleContext.extractedDir`):
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/overview"
```

Markdown (concise, LLM-ready format):
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/overview?format=markdown"
```
You can also pass `Accept: text/markdown` instead of `?format=markdown`.

### 4. VM 360° Inspector
Inspects a single VirtualMachine end-to-end (VM, VMI, virt-launcher pods, migrations, PVC → PV → Longhorn Volume chain, Multus NADs, and associated events):
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/vm?namespace=<ns>&vmName=<vm>&format=markdown"
```

### 5. Storage / Longhorn Diagnostics
Inspects Longhorn nodes, disk space/schedulability, volumes, failed replicas, and unbound PVCs/PVs:
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/storage?format=markdown"
```

### 6. Upgrade Diagnostics
Inspects Harvester Upgrade CRs, per-node pre/post-draining stages, system-upgrade-controller Plans, upgrade Jobs, and local bundle upgrade log files:
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/upgrade?format=markdown"
```

### 7. Network / VLAN Diagnostics
Inspects Harvester ClusterNetworks, VlanConfigs, VlanStatuses (including partial node coverage checks), and Multus NetworkAttachmentDefinitions:
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/network?format=markdown"
```

### 8. Node Drain / Maintenance Blocker Diagnostics
Identifies cordoned/draining nodes, potential last-replica VM risks, zero-disruption PDBs, active VMIMs, and un-evicted non-DaemonSet pods. A PDB is a potential drain risk when its selector matches a pod on a selected or cordoned/draining node; zero disruptions alone does not confirm a blocker. Replica risks count running, non-failed replicas and require independent Longhorn health verification. The report flags incomplete checks, including missing namespace coverage:
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/drain?format=markdown"
```

### 9. Raw Bundle Log Quick Scanner
Scans extracted support bundle node logs (`kernel.log`, `kubelet.log`, `rke2-server.log`, `containerd.log`) and pod logs for error signatures or custom keywords:
```bash
curl -s "http://localhost:8080/api/workspaces/<workspace>/versions/<versionID>/diagnostics/logs?scope=all&query=<keyword>&format=markdown"
```

## Recommended Skill Workflow

1. Call `GET /api/workspaces` to identify the target `<workspace>` and `<versionID>`.
2. Call `GET /api/workspaces/<workspace>/versions/<versionID>/diagnostics/overview?format=markdown` (or JSON if you need `bundleContext.extractedDir` programmatically).
3. Review `findings` (sorted `critical` → `warning` → `info`) and `next step` hints.
4. For deep log analysis, search directly under `bundleContext.extractedDir`:
   - Pod logs: `<extractedDir>/logs/<namespace>/`
   - Node logs: `<extractedDir>/nodes/<node>/logs/` (`kernel.log`, `kubelet.log`, `rke2-server.log`, `containerd.log`)
5. Combine with `harvester-support` skills (`harvester-vm-failure`, `harvester-longhorn-failure`, `harvester-upgrade-failures`, `harvester-raw-bundle`) for root cause analysis.

# Support Bundle Diagnostic Dashboard

A local-first web UI, diagnostics suite, and MCP server for exploring and troubleshooting Harvester support bundles and live clusters.

## Features

### Workspace & Version Management
- **Workspaces**: Create dedicated debugging environments for each issue or customer
- **Versions**: Track multiple support bundles over time under the same workspace
- **Bundle & Kubeconfig Upload**: Upload single support bundle zips, multi-part split support bundle zips, or kubeconfig files
- **Runtime Clusters**: Connect directly to live clusters via kubeconfig for `kubectl` and diagnostics without a support bundle

### Diagnostics Suite
Organized to follow a typical Harvester troubleshooting flow, with shared version state and cross-tab navigation:
- **Cluster Overview**: Cluster-wide health summary, warning/critical findings, and support bundle namespace coverage (collected vs. uncollected namespaces)
- **Upgrade**: Inspect Harvester V1 `Upgrade` CRs, V2 `UpgradePlan` phases, `ManagedChart` readiness, SUC plans, upgrade jobs, and bundle upgrade logs, with quick links to Drain Blockers
- **Drain Blockers**: Identify cordoned/draining nodes, potential last-replica VM risks (via CSI `volumeHandle`), zero-disruption PDBs correlated to non-DaemonSet pods on target/draining nodes, active VM migrations (including `evacuationMigration` annotations), un-evicted pods, and check completeness warnings, with one-click drill-down to VM Inspector, Live Migration, or Storage
- **VM Inspector**: End-to-end 360° VM view with an interactive **VM Topology** diagram, `VirtualMachineImage` linkage, PVC → PV → Longhorn volume/replica/disk `dataPath` chain, Multus NAD `spec.config`, and events
- **Live Migration**: Check `virt-launcher` Pod `nodeSelector` and `*.node.kubevirt.io/*` CPU/feature compatibility across nodes, with version VMIM indicators and migration-filtered VM search
- **Storage / Longhorn**: Inspect Longhorn nodes, disk capacity/schedulability, degraded/faulted volumes, failed replicas, and unbound PVCs/PVs
- **Network / VLAN**: Inspect `ClusterNetwork` and `VlanStatus` node coverage and readiness
- **Log Scanner**: Search across extracted node and pod logs by keyword and scope

### Analysis & Exploration
- **Resource Search & History**: Search Kubernetes resources across versions with autocomplete and inspect unified diffs across support bundle versions
- **Interactive Node Explorer**: Built-in online VS Code (`code-server`) that automatically extracts support bundle archives and logs

### AI Agent & MCP Integration
- **Streamable HTTP MCP Server (`/mcp`)**: Exposes 18 tools: read-only queries (`sim_list_workspaces`, `sim_diagnostics_*`, `sim_live_migration_check`, `sim_get`, `sim_resource_history`, `sim_read_log_tail`, `sim_get_kubeconfig`, etc.) plus `sim_import_bundles` / `sim_start_version` for loading bundles and starting simulators, for VS Code Copilot, Claude Code, Cursor, and other MCP clients
- **LLM-Ready Exports**: Every diagnostics view supports `?format=markdown`, **Copy Markdown**, and **Copy API cURL**
- **Triage Skill**: Includes a Claude Code triage workflow in [`.claude/skills/sim-gui-harvester-triage/SKILL.md`](.claude/skills/sim-gui-harvester-triage/SKILL.md), which also documents every MCP tool's parameters and the equivalent REST `curl` fallbacks.

### Utilities & Architecture
- **Kubeconfig Export**: Export a merged kubeconfig across active versions (support bundles and runtime clusters) for `kubectl` or `k9s`
- **Bounded Executor Memory Cache**: Caches successful read-only `kubectl` outputs for immutable support bundles using a byte-bounded LRU cache (default `128 MB`, configurable via `SIM_GUI_CACHE_MAX_MB`), automatically invalidated on container/version lifecycle changes or `?refresh=true`; runtime clusters are never cached
- **Image Cleanup**: Clean Docker containers/images for a single version, a workspace, or all workspaces while preserving uploaded bundle data
- **Auto Update Notifications**: Checks GitHub for newer commits every hour and surfaces update status in the UI
- **Local-First Defaults**: Binds to `127.0.0.1:8080` by default with embedded UI assets, strict input validation, and restricted dev-mode CORS

## Installation

Build both the UI and the Go binaries:

```bash
make build
```

## Usage

After building, start the server with the embedded UI:

```bash
./scripts/start
```

### Server Options

| Flag | Default | Description |
| --- | --- | --- |
| `--addr` | `127.0.0.1:8080` | Address to listen on |
| `--data-dir` | `~/.sim-gui/data` | Directory to store workspaces, bundles, and state |
| `--dev` | `false` | Dev mode (disables serving embedded static UI and enables local Vite CORS) |

### Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `SIM_GUI_CACHE_MAX_MB` | `128` | Max memory (in MB) for the support bundle read-only `kubectl` LRU cache (`0` disables caching) |

Once started, open `http://localhost:8080` for the web UI, or connect an MCP client to `http://localhost:8080/mcp`:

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

### Standalone CLI

The `sim-cli` commands `create`, `list`, `delete`, and `export` operate directly
on Docker. They are standalone tools and are not integrated with the server API
or its workspace and version state. They may still list or affect containers
managed by the server, so avoid using them to manage server-owned instances.
The `server` command starts the API and UI server.

The server's support-bundle simulator operations use a runtime interface. The
currently implemented runtime is Docker; Kubernetes deployment is not yet
available. The standalone CLI continues to use Docker directly.

## Development

For development setup and contributing guidelines, please see [CONTRIBUTING.md](CONTRIBUTING.md).

### Release Workflow

- Push an RC tag such as `v1.2.3-rc1` to automatically build binaries, create a
  pre-release, and upload the binaries and checksums to it.
- For other tags, publish a release manually on GitHub (choosing whether it is a
  pre-release). Publication triggers the build and uploads assets to that release.
- To retry an existing release, rerun the workflow or use **Run workflow** with
  its tag. Existing assets are replaced without changing release metadata.
# Support Bundle Diagnostic Dashboard

A local-first web UI, diagnostics suite, and MCP server for exploring and troubleshooting Harvester support bundles and live clusters.

## Features

### Workspace & Version Management
- **Workspaces**: Create dedicated debugging environments for each issue or customer
- **Versions**: Track multiple support bundles over time under the same workspace
- **Bundle & Kubeconfig Upload**: Upload single support bundle zips, multi-part split support bundle zips, or kubeconfig files
- **Resumable browser uploads**: Uploads are verified and saved in 16 MiB chunks on the existing data volume; after a refresh or backend restart, select the same files in the same order to resume.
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
- **Bounded Executor Memory Cache**: With Docker and Kubernetes simulators, caches successful read-only `kubectl` outputs for immutable support bundles using a per-user byte-bounded LRU cache (default `128 MB`, configurable via `SIM_GUI_CACHE_MAX_MB`), automatically invalidated on simulator/version lifecycle changes or `?refresh=true`; runtime clusters are not cached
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
| `--runtime` | `docker` | Simulator runtime: `docker` or `kubernetes` |

### Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `SIM_GUI_CACHE_MAX_MB` | `128` | Per-user max memory (in MB) for the support bundle read-only `kubectl` LRU cache (`0` disables caching) |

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

For a remote deployment using `mcp-remote` (requires Node.js and `npx`), add
the following to the `servers` object in VS Code's MCP configuration:

```json
"sim-gui-remote": {
  "type": "stdio",
  "command": "npx",
  "args": [
    "-y",
    "mcp-remote",
    "https://sim-gui.192.168.122.100.sslip.io/mcp"
  ],
  "env": {
    "NODE_TLS_REJECT_UNAUTHORIZED": "0"
  }
}
```

Replace the URL with your deployment's address. The environment variable
disables TLS certificate verification for this process and permits
man-in-the-middle attacks; use it only for trusted internal testing. Prefer a
trusted certificate matching the hostname and omit the variable. The default
local authentication mode accepts requests without login, so do not expose it
to untrusted networks.
If GitHub OAuth is enabled for Kubernetes Ingress, MCP clients do not
automatically reuse the browser's login session. For a temporary cookie-based
setup, pass the oauth2-proxy session cookie as an HTTP header; this is not the
standard MCP OAuth flow. The bridge supports a local header file as described
below. An explicit Helm option can expose `/mcp` without OAuth; anyone who can
reach it can use the MCP tools in a separate shared `local` scope. See the
[Kubernetes deployment guide](deploy/README.md) for the security implications.

#### Import local bundles into a remote server

The HTTP MCP server reads `sim_import_bundles.paths` on the **server**, not on
the MCP client. To import files from your computer into Kubernetes, build the
local bridge and configure it instead of `mcp-remote`:

```bash
mkdir -p bin
go build -o bin/sim-cli .
```

```json
"sim-gui-remote": {
  "type": "stdio",
  "command": "/absolute/path/to/sim-cli",
  "args": [
    "mcp-bridge",
    "--url", "https://sim-gui.example.com",
    "--header-file", "/absolute/path/to/sim-gui-headers.txt"
  ]
}
```

The optional header file uses the same format as `mcp-remote`: one `Name: value`
header per line, with blank lines and lines beginning with `#` ignored.
For cookie authentication, put the `Cookie: <cookie-name>=<session-cookie>`
header in this file. Keep it outside the repository and restrict access to the
file (for example, `chmod 600`). The bridge sends these headers only to the
configured server origin, for both MCP requests and local bundle uploads.
Treat session cookies as passwords and use a trusted HTTPS certificate.

Restart the MCP connection after updating the configuration. The bridge
forwards the remote tools, while `sim_import_bundles` uploads local files or
directories to a **required existing workspace**. It supports multiple bundles,
split parts, chronological ordering, `autoStart`, and `waitReady`. The bridge
hashes the files and uploads them in verified chunks. After interruption or
cancellation, repeat the same call with unchanged files, modification times,
and options to reuse its unfinished session and skip confirmed chunks. The
same configured headers, including the cookie, authenticate every request.
Expired authentication is reported as an error.

An import failure may leave earlier versions in the workspace; inspect it before
deleting the failed session and retrying. List batch sessions with
`GET /api/workspaces/<workspace>/uploads?mode=mcp` and delete a failed session
with `DELETE /api/workspaces/<workspace>/uploads/<session-id>`, using the same
authentication. If the server restarts during batch import, the session fails
rather than automatically repeating a possibly partial import. Large uploads
may require longer ingress request timeouts.

Browser version uploads use a separate, compatible resumable import mode. The
browser hashes each file before uploading; progress counts only chunks
confirmed by the backend. Select the
same files in the same order after an interruption. Different files start a
new session without deleting the old one. Sessions expire 24 hours after the
last confirmed chunk or import update (active imports are not expired);
each user may have up to four unfinished sessions and 8 GiB reserved across
browser and bridge uploads, with a 4 GiB limit per session. The backend verifies
the full files before importing,
and reports completion only after a version is saved. Allow additional PVC
space for the uploaded chunks, assembly, and archive extraction. The existing
deployment must continue to mount the same data volume after an update. This
first version requires a single backend instance; the Helm deployment uses a
Recreate strategy.

Simulator startup can take substantial time for large bundles. The workspace
shows Starting, Initializing, Ready, a confirmed start failure, or an unknown
status. After 30 minutes it warns that startup is slow; it does not stop or
delete the instance, and the status can still become Ready. A readiness wait
error after a successful start is reported separately from a start failure.
The optional cross-user administration page requires explicit OAuth
administrator IDs; see the [deployment guide](deploy/README.md).

Use a trusted HTTPS certificate. For trusted internal testing with a
self-signed certificate only, add `--insecure` to the bridge arguments; this
disables certificate verification and permits man-in-the-middle attacks.
`--header-file` requires HTTPS; when used with `--insecure`, credentials may
be exposed to an impersonating server. The server must be upgraded to a
version supporting the upload endpoint.

### Standalone CLI

The `sim-cli` commands `create`, `list`, `delete`, and `export` operate directly
on Docker. They are standalone tools and are not integrated with the server API
or its workspace and version state. They may still list or affect containers
managed by the server, so avoid using them to manage server-owned instances.
The `server` command starts the API and UI server.

### Kubernetes runtime

The Kubernetes runtime uses a single server replica and a shared Longhorn RWO
PVC for the server, simulators, and editor. Each simulator uses a ClusterIP
Service and a Traefik TCP passthrough route; no
Docker socket or per-bundle image build is needed.

See the [deployment guide](deploy/README.md) for prerequisites, image
build/push, Helm installation and upgrades, access, and operational limitations.

## Development

For development setup and contributing guidelines, please see [CONTRIBUTING.md](CONTRIBUTING.md).

### Release Workflow

- Push an RC tag such as `v1.2.3-rc1` to automatically build binaries, create a
  pre-release, and upload the binaries and checksums to it.
- For other tags, publish a release manually on GitHub (choosing whether it is a
  pre-release). Publication triggers the build and uploads assets to that release.
- To retry an existing release, rerun the workflow or use **Run workflow** with
  its tag. Existing assets are replaced without changing release metadata.
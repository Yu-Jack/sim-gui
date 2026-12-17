# Support Bundle Diagnostic Dashboard

A local-first web UI, diagnostics suite, and MCP server for exploring and troubleshooting Harvester support bundles and live clusters.

## Feature Inventory

The table below summarizes the user-visible capabilities, how they are used,
and why they are useful.

| Area | Feature | What it does | Purpose |
| --- | --- | --- | --- |
| Workspace & data | Workspaces and versions | Organizes investigations into workspaces and stores multiple support-bundle or runtime-cluster versions in each workspace. | Keep evidence for separate cases together and compare a cluster over time. |
| Workspace & data | Bundle and kubeconfig import | Imports support-bundle ZIPs, split bundle parts, or a kubeconfig. Bundle parts are grouped and bundle versions are ordered chronologically. | Load collected evidence or connect a workspace to a live cluster. |
| Workspace & data | Resumable uploads | Browser and `sim-cli mcp-bridge` uploads use verified chunks and can resume an interrupted upload when the same files and options are supplied again. | Make large bundle transfers more resilient to refreshes, restarts, and network interruptions. |
| Workspace & data | Simulator lifecycle | Starts, stops, reports readiness for, and deletes bundle simulators; shows startup states and slow-start warnings without automatically stopping a slow simulator. | Provide a queryable Kubernetes environment for a support bundle. |
| Workspace & data | Live runtime clusters | Uses an imported kubeconfig to run diagnostics against a live cluster without creating a support-bundle simulator. | Investigate current cluster state when no bundle is available. |
| Diagnostics | Cluster overview | Summarizes nodes, unhealthy pods, Longhorn volumes, VMs, CPU model support, upgrades, warning events, and bundle namespace coverage. | Find the main health signals and choose the next diagnostic area. |
| Diagnostics | Upgrade | Examines Harvester V1 `Upgrade` resources, V2 `UpgradePlan` phases, `ManagedChart` readiness, SUC plans, upgrade jobs, and bundle upgrade logs. | Find upgrade progress, blocked resources, or failures. |
| Diagnostics | Drain blockers | Correlates cordoned/draining nodes with potential last-replica VM risks, zero-disruption PDBs, active migrations (including `evacuationMigration` annotations), and un-evicted pods; reports incomplete checks. | Explain why node maintenance or an upgrade drain may be stuck. |
| Diagnostics | VM inspector and topology | Connects VM/VMI, images, launcher pods, migrations, PVC/PV/Longhorn volume and replica/disk paths, Multus network attachments, and events. | Trace a VM issue across its compute, storage, and network dependencies. |
| Diagnostics | Live migration | Evaluates launcher-pod scheduling constraints and node KubeVirt CPU/feature labels; shows migration history and can filter to VMs with migration records. | Identify node compatibility or scheduling constraints affecting migration. |
| Diagnostics | Storage / Longhorn | Shows Longhorn nodes and disk capacity/schedulability, volume health, replica failures, and unbound PVCs/PVs. | Locate storage pressure and volume or claim problems. |
| Diagnostics | Network / VLAN | Inspects `ClusterNetwork`, `VlanConfig`, `VlanStatus`, node coverage, readiness, and Multus network attachments. | Diagnose VLAN configuration and VM network connectivity issues. |
| Diagnostics | Log search and context | Searches extracted node and pod logs by keyword and scope, then reads a selected range or surrounding lines. | Find the relevant error and retain enough surrounding context to interpret it. |
| Exploration | Resource search and YAML | Searches Kubernetes resources with autocomplete and opens resource YAML from a selected version. | Quickly locate objects referenced by a diagnostic finding. |
| Exploration | Resource history and diff | Compares a resource across workspace versions, including unified YAML and label-only differences. | Pinpoint configuration or status changes across upgrades or bundle captures. |
| Exploration | Node Explorer | Opens a shared browser-based VS Code (`code-server`) view of bundle files and logs, with links to relevant files/lines. | Inspect raw collected evidence when structured diagnostics are not enough. The editor is shared and can access other folders; use only in a trusted deployment. |
| Collaboration | Workspace sharing | In OAuth mode, grants another signed-in user read-only access to a workspace; Kubernetes Secret resources are excluded from shared views. | Let colleagues review evidence without granting workspace-management access. |
| Administration | Admin dashboard | In OAuth mode, designated GitHub administrators can view users, workspaces, simulator states, and storage usage, and open workspaces read-only. | Monitor usage and help troubleshoot user workspaces without changing them. |
| AI & integration | Optional AI assistant | With the Kubernetes deployment's AI sidecar enabled, provides read-only diagnostic assistance using Ollama or GitHub Copilot; workspace views can scope the conversation to that workspace. Responses show tool-call references, failures, and server-side truncation. | Ask natural-language questions about diagnostics while keeping the assistant's tools read-only. Questions and results are sent to the configured model provider; tool source identifiers are saved with the conversation in the browser. Diagnostic links re-run the query and may differ from the original result. |
| AI & integration | MCP server | Provides 18 Streamable HTTP tools at `/mcp` for MCP clients such as VS Code Copilot, Claude Code, and Cursor. | Let an agent query diagnostics or, for the explicit setup tools, import bundles and start simulators. |
| AI & integration | LLM-ready diagnostics | Diagnostic reports can be returned as Markdown; the UI also provides **Copy Markdown** and **Copy API cURL** actions. | Reuse findings in tickets, notes, or an AI conversation. |
| Utilities | Kubeconfig export | Exports a merged kubeconfig for workspace versions, including runtime clusters, for tools such as `kubectl` and `k9s`. | Continue investigation with standard Kubernetes tools. |
| Utilities | Image cleanup | Cleans simulator containers/images for a version, workspace, or all workspaces while retaining uploaded bundle data. | Reclaim simulator disk space without deleting investigation evidence. |
| Utilities | Executor cache | Caches successful read-only `kubectl` results for bundle simulators in a per-user, byte-bounded LRU cache (default `128 MB`) for up to 30 minutes from insertion. Expired entries are removed on access; runtime clusters are not cached. | Reduce repeated queries while preserving fresh results for live clusters. |
| Utilities | Update notification | Checks GitHub for newer commits hourly and displays update status in the UI. | Make users aware of available application updates. |
| Platform & security | Local-first server | Defaults to `127.0.0.1:8080`, serves embedded UI assets, and uses local identity unless OAuth is configured. Dev-mode CORS is restricted to local development origins. | Keep a local installation private by default; configure authentication and trusted HTTPS before remote exposure. |

### MCP Tool Reference

The 18 tools are grouped by their primary use. Only `sim_import_bundles` and
`sim_start_version` change server-side workspace/simulator state; the remaining
tools are queries or exports.

| Tool | Purpose |
| --- | --- |
| `sim_list_workspaces` | List workspaces, versions, and runtime status. |
| `sim_import_bundles` | Import support bundles or kubeconfigs from paths on the server; use `sim-cli mcp-bridge` for files on the MCP client's computer. |
| `sim_start_version` | Start a simulator for a workspace version and optionally wait for readiness. |
| `sim_get_kubeconfig` | Write a kubeconfig under the server data directory and return its path and usage guidance. |
| `sim_diagnostics_overview` | Run the initial cluster health triage for one version. |
| `sim_diagnostics_overview_compare` | Compare overview findings across versions of a workspace. |
| `sim_list_vms` | List VM namespaces and names for a version. |
| `sim_diagnostics_vm` | Inspect a VM and its compute, storage, network, migration, and event relationships. |
| `sim_diagnostics_storage` | Diagnose Longhorn, disk, volume, replica, PVC, and PV state. |
| `sim_diagnostics_upgrade` | Diagnose Harvester upgrade resources, jobs, and logs. |
| `sim_diagnostics_network` | Diagnose ClusterNetwork, VLAN, and Multus resources. |
| `sim_diagnostics_drain` | Identify node drain blockers and related VM, PDB, migration, and pod risks. |
| `sim_diagnostics_logs` | Search extracted support-bundle logs. |
| `sim_read_log_tail` | Read a selected range or context from a bundle, pod, or node log. |
| `sim_live_migration_check` | Evaluate VM launcher-pod scheduling and node compatibility for live migration. |
| `sim_list_resources` | List names of Kubernetes resources in a version, including custom resources. |
| `sim_get` | Run a scoped `kubectl get` query against a workspace version. |
| `sim_resource_history` | Compare one resource across running versions, optionally focusing on labels. |

The [Harvester triage skill](.claude/skills/sim-gui-harvester-triage/SKILL.md)
documents MCP parameters and equivalent REST `curl` fallbacks.

## Installation

Build the UI and the supported Go binaries:

```bash
make build
```

The build produces binaries for Linux `amd64`/`arm64` and macOS `arm64`; it
does not currently produce a macOS `amd64` binary. The UI assets are embedded
in the server binary.

## Usage

After building, start the server with the embedded UI. The helper selects the
binary matching the current OS and architecture:

```bash
./scripts/start
```

Or run the binary directly, for example on Apple Silicon:

```bash
./bin/sim-cli-darwin-arm64 server
```

### Server Options

| Flag | Default | Description |
| --- | --- | --- |
| `--addr` | `127.0.0.1:8080` | Address to listen on |
| `--data-dir` | `~/.sim-gui/data` | Directory to store workspaces, bundles, and state |
| `--dev` | `false` | Dev mode (disables serving embedded static UI and enables restricted CORS for local development origins) |
| `--runtime` | `docker` | Simulator runtime: `docker` or `kubernetes` |

### Selected Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `SIM_GUI_CACHE_MAX_MB` | `128` | Docker: per-user maximum `kubectl` LRU cache size in MiB. Kubernetes: maximum size of one cached `kubectl` result; Redis bounds the shared cache separately. `0` disables this cache. |
| `SIM_GUI_AUTH_MODE` | `local` | Authentication mode: `local` or `oauth`. OAuth mode requires the OAuth proxy URL below. |
| `SIM_GUI_OAUTH_AUTH_URL` | unset | OAuth proxy endpoint used to validate the signed-in user's session; required when `SIM_GUI_AUTH_MODE=oauth`. |
| `SIM_GUI_ALLOW_UNAUTHENTICATED_MCP` | `false` | When explicitly `true` with OAuth mode, allows unauthenticated `/mcp` requests in the shared `local` scope. Treat this as a public write-capable endpoint. |
| `SIM_GUI_ADMIN_GITHUB_IDS` | unset | Comma-separated immutable GitHub numeric user IDs allowed to access the administration dashboard in OAuth mode. |
| `SIM_GUI_AI_ENABLED` | `false` | Enables the AI assistant when using the Kubernetes runtime and its sidecar is configured. |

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
    "https://sim-gui.example.com/mcp"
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

The Kubernetes runtime uses one desired server replica and a shared RWX PVC for
the server, simulators, and editor. Rolling updates temporarily overlap server
Pods; avoid writes during the overlap. An RWO PVC is also supported with all
consumers on the server's node. Each simulator uses a ClusterIP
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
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
- **Bounded Executor Memory Cache**: With Docker, caches successful read-only `kubectl` outputs for immutable support bundles using a byte-bounded LRU cache (default `128 MB`, configurable via `SIM_GUI_CACHE_MAX_MB`), automatically invalidated on container/version lifecycle changes or `?refresh=true`; Kubernetes simulators and runtime clusters are not cached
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

For a remote deployment using `mcp-remote` (requires Node.js and `npx`), add
the following to the `servers` object in VS Code's MCP configuration:

```json
"sim-gui-remote": {
  "type": "stdio",
  "command": "npx",
  "args": [
    "-y",
    "mcp-remote",
    "https://sim-gui.internal/mcp"
  ],
  "env": {
    "NODE_TLS_REJECT_UNAUTHORIZED": "0"
  }
}
```

Replace the URL with your deployment's address. The environment variable
disables TLS certificate verification for this process and permits
man-in-the-middle attacks; use it only for trusted internal testing. Prefer a
trusted certificate matching the hostname and omit the variable. The sim-gui
server has no built-in authentication, so do not expose it to untrusted networks.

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
  "args": ["mcp-bridge", "--url", "https://sim-gui.internal"]
}
```

Restart the MCP connection after updating the configuration. The bridge
forwards the remote tools, while `sim_import_bundles` streams local files or
directories to the server. It supports multiple bundles, split parts,
chronological ordering, `workspace`, `autoStart`, and `waitReady`. The request
limit is 4 GiB total; uploaded files are temporarily staged in the server data
directory, so allow enough PVC space for staging and extraction. Staging files
are removed on completion or request failure; an abrupt server termination can
leave them behind. Large uploads may also require longer ingress request
timeouts. If an import fails, earlier versions may already exist; check the
workspace before retrying.

Use a trusted HTTPS certificate. For trusted internal testing with a
self-signed certificate only, add `--insecure` to the bridge arguments; this
disables certificate verification and permits man-in-the-middle attacks. The
server must be upgraded to a version supporting the upload endpoint.

### Standalone CLI

The `sim-cli` commands `create`, `list`, `delete`, and `export` operate directly
on Docker. They are standalone tools and are not integrated with the server API
or its workspace and version state. They may still list or affect containers
managed by the server, so avoid using them to manage server-owned instances.
The `server` command starts the API and UI server.

### Kubernetes runtime

The Kubernetes runtime is intended for a **single** sim-gui server replica
running inside the cluster. It creates a separate Deployment and NodePort Service
for each workspace version and a shared code-server Deployment. No Docker socket
or per-bundle image build is needed. The server, simulators and editor share a
Longhorn `ReadWriteOnce` PVC and are scheduled on the server Pod's node.
Workspace metadata (`data.json`), bundles and simulator state persist on the PVC.
Stopping a simulator retains its NodePort; cleaning it removes its Deployment,
Service and simulator state but preserves the bundle. Simulator startup reloads
the bundle and regenerates its credentials, so download a fresh kubeconfig after
a stop/start or Pod recreation; changes made directly to the simulator API are
not guaranteed to survive.

Simulator processes run with the server's UID and GID so their state can be
removed by the server. A root init container prepares ownership of existing
state. When cleaning older root-owned state, the server may create a temporary
root cleanup Pod scoped to that version's state directory. The namespace must
allow these containers, and the server's service account needs permission to
create and delete Pods.

Build both images locally (defaults to `linux/amd64`):

```bash
make docker-build
```

The default image names are `sim-gui:dev` and `sim-gui-simulator:dev`. Set
`REGISTRY` to add a registry and namespace prefix and `TAG` to override `dev`,
and `PUSH=true` to push directly to a registry accessible by the cluster:

```bash
make docker-build REGISTRY=registry.example.com/namespace TAG=example PUSH=true
```

Use `make docker-build-server` or `make docker-build-simulator` to build one
image. Override `IMAGE_PLATFORM`, `SERVER_IMAGE` or `SIMULATOR_IMAGE` as needed.
By default, `--load` loads a single-platform image into local Docker.
With `PUSH=true`, `--push` publishes images instead of loading them locally.

The simulator image extends `rancher/support-bundle-kit:master-head`; the build
argument `KUBECTL_VERSION` can override the default `v1.33.9` in either image.
Pin and maintain image versions appropriate for your environment.

The [Helm chart](deploy/sim-gui/) creates the PVC, service account, namespaced
RBAC, ClusterIP Service and server Deployment. Configure the image repositories,
tags, Longhorn storage class and size in [values.yaml](deploy/sim-gui/values.yaml)
or supply overrides when installing. Set `nodeHost` to an IP address or DNS name
reachable by users for simulator NodePorts and, without Ingress, the editor.

The release namespace is selected by Helm's `--namespace` option, not by
`values.yaml`; the suggested namespace is `sim-gui`. Set `NAMESPACE` to use a
different one. Create it and a Secret containing a non-empty `password` key for
code-server. Keep the password file private and outside the repository:

```bash
NAMESPACE=sim-gui
kubectl create namespace "$NAMESPACE"
kubectl -n "$NAMESPACE" create secret generic sim-gui-editor \
  --from-file=password=/path/to/password-file
helm upgrade --install sim-gui ./deploy/sim-gui --namespace "$NAMESPACE" --create-namespace \
  --set-string nodeHost=NODE_ADDRESS \
  --set-string image.repository=REGISTRY/sim-gui \
  --set-string simulatorImage.repository=REGISTRY/sim-gui-simulator
kubectl -n "$NAMESPACE" rollout status deployment/sim-gui
```

The Secret must contain the `password` key; set `codeServer.existingSecret` if
using a different name. The chart retains its PVC when uninstalled to protect
workspace data. Delete the PVC manually only when the data is no longer needed.

To expose the UI through Traefik, enable the Ingress:

```bash
helm upgrade --install sim-gui ./deploy/sim-gui --namespace "$NAMESPACE" --create-namespace \
  --set-string nodeHost=NODE_ADDRESS \
  --set-string image.repository=REGISTRY/sim-gui \
  --set-string simulatorImage.repository=REGISTRY/sim-gui-simulator \
  --set ingress.enabled=true
```

The defaults use Traefik's `websecure` entrypoint and `sim-gui.internal`.
When Ingress is enabled, Node Explorer uses `/editor/` on the same origin as
the UI. The chart creates a Traefik Middleware to strip this prefix; the
Traefik Kubernetes CRD provider must be enabled. Configure `ingress.className`,
`ingress.host`, and `ingress.annotations` for your controller. The hostname
must resolve to the Ingress controller. HTTPS requires the controller's
entrypoint to enable TLS and use a default certificate. Browsers will warn if
the certificate is untrusted or does not match the hostname.

For initial access use `kubectl -n "$NAMESPACE" port-forward service/sim-gui 8080:8080`, then open
`http://localhost:8080`. The server image defaults to
`server --addr=0.0.0.0:8080 --data-dir=/data --runtime=kubernetes`. If its
container name differs from `sim-gui`, set `SIM_GUI_CONTAINER_NAME` accordingly.
The PVC root must be mounted read-write at `--data-dir`; it must allow UID/GID
1000 to write. Import paths passed to MCP refer to the server filesystem; use
the UI upload for files on your computer. The kubeconfig download uses the
configured node address and each simulator's NodePort; `sim_get_kubeconfig`
instead writes a file inside the server Pod.

**Limitations:** The Kubernetes runtime has been smoke-tested with a synthetic
bundle on one Harvester/Longhorn cluster; other cluster configurations and
real-world bundles need further validation. Pod recreation on the same node is
managed by Deployments, but automatic recovery after a node failure is not
guaranteed: an RWO volume may remain attached to the old node before the server
starts and reconciles simulator placement.
Without Ingress, the editor uses password-protected **HTTP** via NodePort.
The sim-gui server has no built-in authentication; expose it only on a trusted
network. OAuth and image publishing are not included.

## Development

For development setup and contributing guidelines, please see [CONTRIBUTING.md](CONTRIBUTING.md).

### Release Workflow

- Push an RC tag such as `v1.2.3-rc1` to automatically build binaries, create a
  pre-release, and upload the binaries and checksums to it.
- For other tags, publish a release manually on GitHub (choosing whether it is a
  pre-release). Publication triggers the build and uploads assets to that release.
- To retry an existing release, rerun the workflow or use **Run workflow** with
  its tag. Existing assets are replaced without changing release metadata.
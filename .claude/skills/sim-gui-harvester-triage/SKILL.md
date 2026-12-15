---
name: sim-gui-harvester-triage
description: "Triage Harvester support bundles and runtime clusters via sim-gui MCP tools (with automatic REST API curl fallback), then hand off deep root-cause analysis to harvester-support skills."
---

# Harvester Support Bundle Triage Workflow (via sim-gui)

Use this skill whenever investigating a Harvester support bundle or live cluster loaded in `sim-gui` (`http://localhost:8080`).

## Access Mode: MCP First, `curl` Fallback

1. **Preferred (MCP)**: If the `sim-gui` MCP server (`http://localhost:8080/mcp`) is connected, call the `sim_*` tools directly (`sim_list_workspaces`, `sim_import_bundles`, `sim_start_version`, `sim_list_vms`, `sim_list_resources`, `sim_diagnostics_overview`, `sim_diagnostics_overview_compare`, `sim_diagnostics_vm`, `sim_diagnostics_storage`, `sim_diagnostics_upgrade`, `sim_diagnostics_network`, `sim_diagnostics_drain`, `sim_live_migration_check`, `sim_diagnostics_logs`, `sim_read_log_tail`, `sim_resource_history`, `sim_get`, `sim_get_kubeconfig`).
2. **Fallback (`curl`)**: If `sim_*` MCP tools are not available in this session, call the equivalent REST endpoints with `?format=markdown`:
   - In local mode, list workspaces: `curl -s "http://localhost:8080/api/workspaces"`. OAuth deployments require a browser session and do not support CLI login in this stage. An explicitly enabled unauthenticated MCP bypass uses the separate `local` user scope.
   - Administrators explicitly configured by GitHub numeric ID can access `GET /api/admin/workspaces` with their OAuth browser session. It returns user IDs (plus the GitHub `login` once that user has signed in since the feature was added), workspaces with `runningCount` and per-version `running`, plus `cpuMillicores` / `memoryBytes` for running simulators; each is null or omitted when it cannot be determined, never 0. It excludes external kubeconfig versions and has no MCP equivalent.
   - Dashboard AI chat, when enabled in Kubernetes, uses `POST /api/chat/sessions` (JSON `{}`), `POST /api/chat/sessions/<id>/messages` (JSON `{"text":"..."}`, streaming SSE), and `DELETE /api/chat/sessions/<id>`. SSE `evidence` events identify actual tool calls, workspace/version and selected resource identifiers when supplied, failures, and server-side truncation; they do not contain raw tool output. The browser saves these identifiers with the conversation. It requires the authenticated browser's user scope and is not a replacement for the MCP tools or these diagnostic fallbacks.
   - In OAuth mode, workspace owners can manage named GitHub-user grants with `GET /api/workspaces/<ws>/shares`, `POST` to the same path with `{"recipientLogin":"<login>"}`, and `DELETE /api/workspaces/<ws>/shares/<recipient-github-id>`. A recipient must sign in to sim-gui once before their login can be resolved. `GET /api/shared/workspaces` lists grants for the current user. Shared read-only workspace APIs use `/api/shared/users/<owner-github-id>/workspaces/<ws>/...`; AI uses the same workspace path with `/chat/sessions` and `/chat/sessions/<id>/messages`, and is scoped to that single workspace. Access is rechecked for each request; workspace changes, simulator actions, and kubeconfig export are not permitted.
   - Import local bundles (auto-groups `.zip.001`/`.zip.aa`, sorts chronologically into `v1/v2/v3`, auto-starts): `curl -s -X POST "http://localhost:8080/api/workspaces/import" -H "Content-Type: application/json" -d '{"paths":["/path/to/supportbundle.zip"]}'`. In OAuth mode, server-side paths must be inside the current user's data directory; use the browser upload for external files.
   - Remote client files: use the local `sim-cli mcp-bridge` for `sim_import_bundles` (see README). Direct HTTP MCP and the JSON import endpoint read paths on the server. Upload fallback for one file: `curl -sS -X POST "http://localhost:8080/api/workspaces/import/upload" -F 'options={"workspace":"example","autoStart":false}' -F 'file=@/path/to/supportbundle.zip;headers="X-Import-Group: 0";headers="X-Import-Mtime: 2026-01-10T08:00:00Z"'`. Set the timestamp to the file's actual modification time. The multipart request uses an `options` JSON field (`workspace`, `autoStart`, `waitReady`) first, followed by `file` parts with `X-Import-Group` (zero-based directory group) and `X-Import-Mtime` (RFC3339 timestamp) headers. Total request limit: 4 GiB.
   - Browser version uploads and MCP bridge batch imports use authenticated workspace-scoped resumable sessions. For browser mode, `POST /api/workspaces/<ws>/uploads` accepts `{"files":[{"name":"example.zip","size":123,"sha256":"<64 lowercase hex characters>"}]}`. For MCP batch mode, add `"mode":"mcp","import":{"autoStart":false,"waitReady":false}` and add `group` (zero-based directory group) and `mtime` (RFC3339 timestamp) to each file. `GET` on the same path lists unfinished browser sessions; append `?mode=mcp` for batch sessions. `GET /api/workspaces/<ws>/uploads/<id>` returns one session, including `chunks` keyed by `<file-index>-<chunk-index>`, `savedBytes`, `totalBytes`, `chunkSize`, `state`, and any `error`, browser `versionID`, or MCP `result`. Upload a chunk using `PUT /api/workspaces/<ws>/uploads/<id>/files/<file-index>/chunks/<chunk-index>` with the raw body and `X-Chunk-SHA256` header; `POST .../<id>/complete` starts import, and `DELETE .../<id>` cancels a non-processing session. Browser mode may retry failed imports; MCP batch failures require inspecting the workspace before deleting the session and retrying. Chunk size is 16 MiB except for each file's final chunk; session total is at most 4 GiB. Sessions expire after 24 hours of inactivity; active imports are not expired. Completion is asynchronous: poll the session until `complete` or `failed`.
   - Export merged kubeconfig: `curl -s -o /tmp/sim-<ws>.kubeconfig "http://localhost:8080/api/workspaces/<ws>/kubeconfig"` (single version: `.../api/workspaces/<ws>/versions/<ver>/kubeconfig`)
   - Resource history across versions: `curl -s -X POST "http://localhost:8080/api/workspaces/<ws>/resource-history" -H "Content-Type: application/json" -d '{"resource":"<ns>/<type>/<name>"}'`
   - List VMs: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/vms"`
   - Overview: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/overview?format=markdown"`
   - Overview comparison: `curl -sG "http://localhost:8080/api/workspaces/<ws>/diagnostics/overview/compare" --data-urlencode "versionIDs=<v1>" --data-urlencode "versionIDs=<v2>"` (repeat `versionIDs` in comparison order; add `--data-urlencode "refresh=true"` to bypass cached kubectl output)
   - VM 360°: `curl -sG "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/vm" --data-urlencode "namespace=<ns>" --data-urlencode "vmName=<vm>" --data-urlencode "format=markdown"`
   - Storage: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/storage?format=markdown"`
   - Upgrade: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/upgrade?format=markdown"`
   - Network: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/network?format=markdown"`
   - Drain Blockers: `curl -s "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/drain?format=markdown"`
   - Log Scanner (`query` is required): `curl -sG "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/logs" --data-urlencode "query=<keyword>" --data-urlencode "scope=all" --data-urlencode "format=markdown"`

   - Drain with optional node scope: add `--data-urlencode "node=<node>"` to the Drain request (use `curl -sG`).
   - Read log content (MCP `sim_read_log_tail`): `curl -sG "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/diagnostics/logs/content" --data-urlencode "path=<bundle-relative path>" --data-urlencode "tailLines=200" --data-urlencode "format=markdown"`. Alternatives to `path`: `namespace`+`podName` (+`container`) or `node`+`logFile`. Use `aroundLine`+`contextLines` or `startLine`+`endLine` instead of `tailLines` for a specific range.
   - Resolve a VM's virt-launcher Pods (JSON): `curl -s -X POST "http://localhost:8080/api/workspaces/<ws>/vm-pods" -H "Content-Type: application/json" -d '{"versionID":"<ver>","namespace":"<ns>","vmName":"<vm>"}'`
   - Live migration check (JSON, **one Pod per request**; `podName` is required, `vmName` is not accepted): `curl -s -X POST "http://localhost:8080/api/workspaces/<ws>/live-migration-check" -H "Content-Type: application/json" -d '{"versionID":"<ver>","namespace":"<ns>","podName":"<virt-launcher-pod>"}'`
   - List resource names (MCP `sim_list_resources`; `namespace` and `resourceType` are both **required** in REST, the optional filters are `keyword` and `version`): `curl -sG "http://localhost:8080/api/workspaces/<ws>/resources" --data-urlencode "namespace=<ns>" --data-urlencode "resourceType=<type>" --data-urlencode "version=<ver>"`
   - Resource YAML of one version: `curl -sG "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/resource-yaml" --data-urlencode "type=<type>" --data-urlencode "name=<name>" --data-urlencode "namespace=<ns>"`
   - Start a version (MCP `sim_start_version`): `curl -s -X POST "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/start"`
   - Check startup: `GET /api/workspaces/<ws>/versions/<ver>/status` returns `running`, `ready`, `active`, `phase` (`starting`, `initializing`, `ready`, `failed`, `stopped`, or `unknown`), and `slowStartup`. A slow startup is a warning after 30 minutes, not proof the instance stopped; status query errors are not stopped results.
   - Start Node Explorer: `curl -s -X POST "http://localhost:8080/api/workspaces/<ws>/versions/<ver>/code-server"`. The JSON `url` may be a relative `/editor/` path with Ingress; resolve it against the sim-gui origin. This starts the editor and prepares its workspace.

> Always use `curl -sG --data-urlencode` for `query`, `namespace`, and `vmName` in fallback mode to avoid shell/URL encoding bugs.
> REST `resource-history` only accepts `{"resource":"<ns>/<type>/<name>"}` (or `<type>/<name>` for cluster-scoped) and returns JSON (each found version also includes a parsed `labels` map). A simulator status lookup failure is reported as `error`, not `stopped`; the `section` / `diffOnly` / `labelPrefix` options exist only on the MCP tool.

## MCP Tool Parameter Quick Reference

The `sim_*` tools are usually **deferred**: before the first call to a tool, load its schema through tool search (e.g. query `sim-gui sim_live_migration_check`). Do not guess arguments. Every tool needs `workspace`; "Required" below lists the rest.

Each tool description starts with its layer: `[Setup]` (workspace/simulator management; only `sim_import_bundles` and `sim_start_version` are `writes`), `[Triage]` (start here: overview / overview compare), `[Diagnose]` (focused modules chosen from overview findings), and `[Drill-down]` (raw resources and logs, only after a report points to a specific object). Follow that order instead of starting with `sim_list_resources` / `sim_get`.

| Tool | Required | Optional |
| --- | --- | --- |
| `sim_list_workspaces` | – | – |
| `sim_import_bundles` | `paths` (array), `workspace` (existing) | `autoStart` (default true), `waitReady` |
| `sim_start_version` | `versionID` | `waitReady` |
| `sim_list_vms`, `sim_diagnostics_overview`, `sim_diagnostics_storage`, `sim_diagnostics_upgrade`, `sim_diagnostics_network` | `versionID` | `format` (`markdown`/`json`; `json` on diagnostics tools also returns MCP `structuredContent`), `refresh` |
| `sim_diagnostics_overview_compare` | – (no `versionID`) | `versionIDs` (array, in order; default: every running version), `refresh`. Markdown only; reports new/changed/ongoing/not-observed/cannot-compare/confirmed-resolved statuses. REST equivalent: `/api/workspaces/<ws>/diagnostics/overview/compare` (repeat required `versionIDs` query parameter) |
| `sim_diagnostics_drain` | `versionID` | `node`, `format`, `refresh` |
| `sim_diagnostics_vm` | `versionID`, `namespace`, `vmName` | `format`, `refresh` |
| `sim_live_migration_check` | `versionID`, `namespace`, and one of `vmName` / `podName` | – |
| `sim_get` | `versionID`, `resourceType` | `name`, `namespace` (omit both for all namespaces), `labelSelector`, and one output mode: YAML (default, truncated at 60 KB), `jsonpath` (expression without the `jsonpath=` prefix), or `labelPrefix` (matching labels grouped into common-to-all vs per-object). `secret`/`secrets` are rejected. MCP-only; there is no REST equivalent (use `kubectl` with the exported kubeconfig instead) |
| `sim_diagnostics_logs` | `versionID`, `query` | `scope` (`all`/`nodes`/`pods`), `node`, `namespace`, `pod`, `maxPerFile` (default 15, max 50), `maxLineLength` (default 500, `0` = untruncated), `format` |
| `sim_read_log_tail` | `versionID`, plus a locator: `path` **or** `namespace`+`podName` (+`container`) **or** `node`+`logFile` | `tailLines`, `aroundLine`+`contextLines` (default 25, max 150), `startLine`+`endLine` (max 300 lines) |
| `sim_list_resources` | `versionID`, `resourceType` | `namespace`, `keyword` |
| `sim_resource_history` | `resourceType`, `name` (no `versionID`; compares all running versions) | `namespace` (omit for cluster-scoped), `section` (`all`/`spec`/`status`), `diffOnly`, `labelPrefix` (comma-separated key prefixes; returns only added/removed/changed labels between consecutive versions, ignoring `section`/`diffOnly`) |
| `sim_get_kubeconfig` | – | `versionID` (omit to merge all running versions) |

`sim_import_bundles` paths refer to the MCP server's filesystem unless connected
through `sim-cli mcp-bridge`, in which case they refer to the client computer.
On an upload/import failure, check the workspace before retrying: earlier
versions may already have been imported.
An import result's `waitError` means starting was accepted but readiness was not
confirmed; check status rather than assuming the simulator stopped. `startError`
instead reports a failure to start.

## Step-by-Step Triage Funnel

1. **Identify Workspace & Version**
   - Call `sim_list_workspaces` (or `GET /api/workspaces`) to confirm the exact `workspace` name and `versionID`.
2. **Start with Cluster Health Overview**
   - Call `sim_diagnostics_overview` first. When the workspace holds several bundles of the same cluster (e.g. pre/mid/post upgrade), call `sim_diagnostics_overview_compare` once instead of one overview per version: it returns a side-by-side summary (versions, node OS/kernel, VM states, default CPU model support, upgrades, events), adjacent-version finding statuses (new, changed, ongoing, not observed, cannot compare, confirmed resolved), and node changes. Failed versions are not skipped. Treat absence as resolved only when the newer overview has sufficient evidence coverage and affirmative recovery evidence; otherwise use the emitted not-observed or cannot-compare status. Then drill into a single version with `sim_diagnostics_overview`.
   - Check:
     - Overall status, Harvester/K8s versions, and **Collected vs Uncollected Namespaces** (do not treat resources in uncollected namespaces as missing on the real cluster). Markdown lists only the uncollected names plus a collected count; the full list is in JSON `bundleContext.collectedNamespaces`. The Harvester Upgrades table shows the newest upgrade plus any not Succeeded; older succeeded ones are only in JSON `data.upgrades`.
     - An uncollected namespace that still has PVCs bound to cluster-scoped PVs / Longhorn volumes, or that the bundle issue description mentions, gets its own `warning` finding (`namespace/<ns>`, `data.uncollectedNamespaces[].pvcs`): the issue's key resources are likely missing, so ask for a new bundle including it. The remaining uncollected namespaces stay one `info` finding.
     - Critical/Warning findings across Nodes, Pods, Longhorn Volumes, VMs, Upgrades, and Warning Events.
     - Warning Events newer than the bundle's `bundleCreatedAt` (+15 min collection grace) are emitted by the simulator at startup (e.g. `ClusterIPNotAllocated`); they are excluded from the total and Top list and counted in `summary.simArtifactEvents`. Runtime versions are not filtered.
     - **CPU Model Compatibility** (`cpuModels`, `cpu-model` findings): the KubeVirt default `cpuModel` and every explicit VM `domain.cpu.model` are matched against node `cpu-model.node.kubevirt.io/<model>=true` labels, with the count of VMs using each model. `0/N` nodes with affected VMs is critical: those virt-launcher pods cannot schedule anywhere. `host-model`/`host-passthrough` are not evaluated.
     - VMs that are `Stopped` while their runStrategy is `Always`/`RerunOnFailure` (or legacy `running: true`) are counted as abnormal (`summary.vmsShouldBeRunning`, `shouldBeRunning: true`) rather than stopped. Harvester sets `Halted` when a user stops a VM, so these VMs failed to (re)start, or the guest shut itself down. Compare `notReadySince` (Ready=False transition time) with the bundle/upgrade time to separate new failures from long-stopped VMs.
     - Unhealthy pods (including `HighRestarts`) carry `lastRestartAt`, `lastRestartReason`, and `lastRestartAge` (relative to bundle creation, e.g. `3d2h before bundle`). Use them to tell restarts during the upgrade window from old, unrelated ones before treating a restart count as a symptom.
3. **Drill Down Based on Findings**
   - **VM / Live Migration issue**: Call `sim_list_vms` → `sim_diagnostics_vm` for the affected VM. Check `evictionStrategy`, `kubeVirtConfig.cpuModel`, PVC → Longhorn Volume health, and Multus NAD status. For an unscheduled `Pending` virt-launcher Pod (e.g. `ErrorUnschedulable`), `sim_diagnostics_vm` adds a **Scheduling Analysis** table (per-node unsatisfied nodeSelector / required node affinity / taint / cordon constraints, plus **Blocking on every node**) and a `scheduling` finding; resources and volume topology are not evaluated.
   - **Storage / Longhorn issue**: Call `sim_diagnostics_storage`. Note any full/unschedulable disks, faulted/degraded volumes, and failed/mismatched replicas along with their `instanceManagerName`.
   - **Node stuck in Maintenance Mode / Drain**: Call `sim_diagnostics_drain`. Check potential last-replica VM risks, zero-disruption PDBs and their matching nodes, active VMIMs, and un-evicted pods. A risk is not a confirmed blocker; verify replica health and eviction events, and heed incomplete-check reasons and uncollected namespaces.
   - **Upgrade failure / stuck**: Call `sim_diagnostics_upgrade`. Inspect V1 Upgrade CR node stages, V2 `UpgradePlan` phase, `ManagedChart` `nonReadyResources`, and failed upgrade Jobs.
   - **Network / VLAN issue**: Call `sim_diagnostics_network`. Check NotReady `VlanStatus` and partial ClusterNetwork node coverage.
4. **Compare a Resource Across Versions or Drop Into `kubectl`**
   - Use `sim_list_resources` to discover names for any CRD (e.g. `settings.harvesterhci.io`, `networkfilesystems.harvesterhci.io`).
   - Use `sim_resource_history` (with `section: "spec"` / `"status"` and `diffOnly: true`) to get compact unified diffs across `v1`, `v2`, `v3`.
   - For node label drift across an upgrade (e.g. CPU models or features dropped by a new kernel), call `sim_resource_history` with `resourceType: "node"` and `labelPrefix: "cpu-model.node.kubevirt.io/,cpu-feature.node.kubevirt.io/"` instead of diffing full node YAML.
   - Use `sim_live_migration_check` (`namespace` + `vmName` or `podName`) to check a `virt-launcher` Pod's nodeSelector, required node affinity, taints, and cordon state against every Node (REST JSON: `nodeResults[].fits` / `mismatches` / `ignoredTaints`, plus `blockingOnAllNodes` and `nodeAffinity`). `not-ready`/`unreachable` taints on Nodes that report `Ready=True` are listed as ignored (simulator artifact), not as blockers.
   - For read-only lookups of one version (a field via `jsonpath`, or node labels via `labelPrefix` such as `cpu-model.node.kubevirt.io/`), prefer `sim_get`: it needs no kubeconfig or shell. To compare the same resource across versions, use `sim_resource_history`.
   - For arbitrary ad-hoc `kubectl` queries or running `harvester-support` playbooks, `sim_get_kubeconfig` writes `<server-data-dir>/users/<user-key>/kubeconfigs/sim-<workspace>[-<versionID>].kubeconfig` on the **server**, not necessarily on the MCP client machine. In Kubernetes, download the kubeconfig through the REST endpoint above when running `kubectl` on the user's computer. Simulator kubeconfigs skip server certificate verification but retain client certificate authentication.
5. **Search or Tail Raw Node & Pod Logs**
   - Call `sim_diagnostics_logs` with a targeted `query` to search across all node/pod logs, or `sim_read_log_tail` to read the trailing N lines of a specific Pod or Node log file (e.g. `kubelet.log`, `instance-manager-*`).
   - If the response indicates the bundle is not yet extracted, ask the user to open **Node Explorer** once for that version (which extracts `nodes/*.zip` into `sim-cli-code-server`).
6. **Deep Root-Cause Hand-Off**
   - Once the failing component is isolated, combine these structured findings with `harvester/harvester-support` playbooks (`harvester-vm-failure`, `harvester-longhorn-failure`, `harvester-maintenance-mode-failure`, `harvester-upgrade-failures`, `harvester-upgrade-v2-failures`, `harvester-managedchart-failure`, `harvester-raw-bundle`) to form the root-cause analysis and remediation steps.

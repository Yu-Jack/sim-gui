# sim-gui Diagnostics API & AI Skill Integration

`sim-gui` exposes a structured Diagnostics API designed to work alongside troubleshooting Skills (such as [harvester/harvester-support](https://github.com/harvester/harvester-support)).

Instead of having an AI agent run 10–15 sequential `kubectl` commands and parse noisy YAML, the agent can call one `sim-gui` endpoint for fast, denoised triage and then drill into specific resources or raw logs under `bundleContext.extractedDir`.

## Endpoints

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
Identifies cordoned/draining nodes, Last Healthy Replica VM blockers, zero-disruption PDBs, active/stuck VMIMs, and un-evicted non-DaemonSet pods:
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

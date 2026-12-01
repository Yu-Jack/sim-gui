package diagnostics

import (
	"fmt"
	"strings"
)

// FormatMarkdown renders a DiagnosticReport into concise, structured Markdown
// optimized for both human review and AI Skill / LLM consumption.
func FormatMarkdown(report *DiagnosticReport) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# Harvester Diagnostics: %s\n\n", report.Module)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Version**: `%s`\n", report.Workspace, report.VersionID)
	fmt.Fprintf(&b, "- **Status**: `%s` (Critical: %d, Warning: %d, Info: %d)\n",
		strings.ToUpper(string(report.Status)), report.Counts.Critical, report.Counts.Warning, report.Counts.Info)
	fmt.Fprintf(&b, "- **Generated At**: %s\n", report.GeneratedAt.UTC().Format("2006-01-02T15:04:05Z"))
	fmt.Fprintf(&b, "- **Summary**: %s\n", report.Summary)

	if report.BundleContext != nil {
		b.WriteString("\n## Context\n\n")
		fmt.Fprintf(&b, "- **Version Type**: `%s`\n", report.BundleContext.VersionType)
		if report.BundleContext.Metadata != nil {
			m := report.BundleContext.Metadata
			if m.KubernetesVersion != "" {
				fmt.Fprintf(&b, "- **Kubernetes Version**: `%s`\n", m.KubernetesVersion)
			}
			if m.BundleCreatedAt != "" {
				fmt.Fprintf(&b, "- **Bundle Created At**: `%s`\n", m.BundleCreatedAt)
			}
			if m.IssueDescription != "" {
				fmt.Fprintf(&b, "- **Issue Description**: %s\n", m.IssueDescription)
			}
			if m.IssueURL != "" {
				fmt.Fprintf(&b, "- **Issue URL**: %s\n", m.IssueURL)
			}
			if m.ProjectNamespaceUUID != "" {
				fmt.Fprintf(&b, "- **Cluster UUID**: `%s`\n", m.ProjectNamespaceUUID)
			}
		}
		if report.BundleContext.HasExtractedFiles {
			fmt.Fprintf(&b, "- **Extracted Bundle Dir**: `%s` (podLogs=%v, nodeLogs=%v)\n",
				report.BundleContext.ExtractedDir, report.BundleContext.HasPodLogs, report.BundleContext.HasNodeLogs)
		}
		if len(report.BundleContext.CollectedNamespaces) > 0 {
			fmt.Fprintf(&b, "- **Collected Namespaces (%d)**: `%s`\n",
				len(report.BundleContext.CollectedNamespaces), strings.Join(report.BundleContext.CollectedNamespaces, "`, `"))
		}
		if len(report.BundleContext.UncollectedNamespaces) > 0 {
			fmt.Fprintf(&b, "- **Uncollected Namespaces (%d)**: `%s`\n",
				len(report.BundleContext.UncollectedNamespaces), strings.Join(report.BundleContext.UncollectedNamespaces, "`, `"))
		}
	}

	if md, ok := report.Data.(MarkdownData); ok && md != nil {
		md.WriteMarkdown(&b)
	}

	b.WriteString("\n## Findings\n\n")
	if len(report.Findings) == 0 {
		if report.Status == HealthStatusUnknown {
			b.WriteString("No findings reported, but diagnostic checks were incomplete (see details/warnings).\n")
		} else {
			b.WriteString("No issues detected.\n")
		}
	} else {
		for _, f := range report.Findings {
			res := ""
			if f.Resource != "" {
				res = fmt.Sprintf(" (`%s`)", f.Resource)
			}
			fmt.Fprintf(&b, "- **[%s][%s]** %s%s: %s\n",
				strings.ToUpper(string(f.Severity)), f.Category, f.Title, res, f.Message)
			if f.Suggestion != "" {
				fmt.Fprintf(&b, "  - *Next step*: %s\n", f.Suggestion)
			}
		}
	}

	if len(report.Warnings) > 0 {
		b.WriteString("\n## Collection Warnings\n\n")
		for _, w := range report.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}

	return b.String()
}

func (ov *OverviewData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Cluster Summary\n\n")
	if ov.HarvesterVersion != "" {
		fmt.Fprintf(b, "- **Harvester Version**: `%s`\n", ov.HarvesterVersion)
	}
	if ov.KubernetesVersion != "" {
		fmt.Fprintf(b, "- **Kubernetes Version**: `%s`\n", ov.KubernetesVersion)
	}
	fmt.Fprintf(b, "- **Nodes**: %d total (%d ready, %d not ready, %d unschedulable)\n",
		ov.Summary.NodesTotal, ov.Summary.NodesReady, ov.Summary.NodesNotReady, ov.Summary.NodesUnschedulable)
	fmt.Fprintf(b, "- **Pods**: %d total (%d unhealthy)\n",
		ov.Summary.PodsTotal, ov.Summary.PodsUnhealthy)
	fmt.Fprintf(b, "- **Longhorn Volumes**: %d total (%d healthy, %d degraded, %d faulted, %d detached)\n",
		ov.Summary.VolumesTotal, ov.Summary.VolumesHealthy, ov.Summary.VolumesDegraded, ov.Summary.VolumesFaulted, ov.Summary.VolumesDetached)
	fmt.Fprintf(b, "- **VirtualMachines**: %d total (%d running, %d stopped, %d abnormal)\n",
		ov.Summary.VMsTotal, ov.Summary.VMsRunning, ov.Summary.VMsStopped, ov.Summary.VMsAbnormal)
	fmt.Fprintf(b, "- **Warning Events**: %d\n", ov.Summary.WarningEventsTotal)

	if len(ov.Nodes) > 0 {
		b.WriteString("\n### Nodes\n\n")
		b.WriteString("| Node | Status | Schedulable | Roles | Kubelet | Pressures |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, n := range ov.Nodes {
			status := "Ready"
			if !n.Ready {
				status = "NotReady"
			}
			sched := "Yes"
			if n.Unschedulable {
				sched = "No (Cordoned)"
			}
			pressures := "None"
			if len(n.Pressures) > 0 {
				pressures = strings.Join(n.Pressures, ", ")
			}
			roles := "-"
			if len(n.Roles) > 0 {
				roles = strings.Join(n.Roles, ",")
			}
			fmt.Fprintf(b, "| `%s` | %s | %s | %s | `%s` | %s |\n",
				n.Name, status, sched, roles, n.KubeletVersion, pressures)
		}
	}

	if len(ov.UnhealthyPods) > 0 {
		b.WriteString("\n### Unhealthy Pods\n\n")
		b.WriteString("| Namespace | Pod | Phase | Reason | Restarts | Node |\n")
		b.WriteString("| --- | --- | --- | --- | ---: | --- |\n")
		for _, p := range ov.UnhealthyPods {
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %s | %d | `%s` |\n",
				p.Namespace, p.Name, p.Phase, p.Reason, p.Restarts, p.NodeName)
		}
	}

	if len(ov.UnhealthyVolumes) > 0 {
		b.WriteString("\n### Unhealthy Longhorn Volumes\n\n")
		b.WriteString("| Volume | State | Robustness | Node | PVC |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, v := range ov.UnhealthyVolumes {
			pvc := "-"
			if v.PVCName != "" {
				pvc = fmt.Sprintf("%s/%s", v.PVCNamespace, v.PVCName)
			}
			fmt.Fprintf(b, "| `%s` | %s | %s | `%s` | `%s` |\n",
				v.Name, v.State, v.Robustness, v.NodeID, pvc)
		}
	}

	if len(ov.AbnormalVMs) > 0 {
		b.WriteString("\n### Abnormal VirtualMachines\n\n")
		b.WriteString("| Namespace | VM | PrintableStatus | Ready | Reason |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, vm := range ov.AbnormalVMs {
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %v | %s |\n",
				vm.Namespace, vm.Name, vm.PrintableStatus, vm.Ready, vm.Reason)
		}
	}

	if len(ov.Upgrades) > 0 {
		b.WriteString("\n### Harvester Upgrades\n\n")
		b.WriteString("| Name | Version | State | Message |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, u := range ov.Upgrades {
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %s |\n",
				u.Name, u.Version, u.State, u.Message)
		}
	}

	if len(ov.RecentWarningEvents) > 0 {
		b.WriteString("\n### Recent Warning Events (Top 15)\n\n")
		limit := len(ov.RecentWarningEvents)
		if limit > 15 {
			limit = 15
		}
		for _, e := range ov.RecentWarningEvents[:limit] {
			fmt.Fprintf(b, "- `%s` **%s** `%s/%s` (x%d): %s\n",
				e.LastTimestamp, e.Reason, e.InvolvedKind, e.InvolvedName, e.Count, e.Message)
		}
	}
}

func (vmData *VMInspectorData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## VM Summary\n\n")
	fmt.Fprintf(b, "- **VM**: `%s/%s` | **Status**: `%s` | **Ready**: `%v`\n",
		vmData.VM.Namespace, vmData.VM.Name, vmData.VM.PrintableStatus, vmData.VM.Ready)
	if vmData.VM.CPUCores > 0 || vmData.VM.Memory != "" {
		fmt.Fprintf(b, "- **Compute**: %d vCPU / %s memory", vmData.VM.CPUCores, defaultString(vmData.VM.Memory, "-"))
		if vmData.VM.EvictionStrategy != "" {
			fmt.Fprintf(b, " | **EvictionStrategy**: `%s`", vmData.VM.EvictionStrategy)
		}
		b.WriteString("\n")
	}
	if vmData.KubeVirtConfig != nil {
		cpuModel := defaultString(vmData.KubeVirtConfig.CPUModel, "<not set>")
		fmt.Fprintf(b, "- **KubeVirt Config**: cpuModel=`%s`\n", cpuModel)
	}
	if vmData.VMI.Exists {
		fmt.Fprintf(b, "- **VMI**: phase=`%s`, node=`%s`", vmData.VMI.Phase, defaultString(vmData.VMI.NodeName, "-"))
		if vmData.VMI.GuestOS != "" {
			fmt.Fprintf(b, ", guestOS=`%s`", vmData.VMI.GuestOS)
		}
		b.WriteString("\n")
	} else {
		b.WriteString("- **VMI**: not present\n")
	}

	if len(vmData.Volumes) > 0 {
		b.WriteString("\n### Storage Chain (Disk → PVC → SC / VMImage → Longhorn)\n\n")
		b.WriteString("| Disk | Source | PVC (Phase) | SC / VMImage | Longhorn Volume | State / Robustness | Details | Node |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
		for _, v := range vmData.Volumes {
			lhState := "-"
			if v.LonghornState != "" || v.LonghornRobustness != "" {
				lhState = fmt.Sprintf("%s / %s", v.LonghornState, v.LonghornRobustness)
			}
			pvcCell := defaultString(v.PVCName, "-")
			if v.PVCPhase != "" {
				pvcCell = fmt.Sprintf("`%s` (%s)", v.PVCName, v.PVCPhase)
			}
			scCell := defaultString(v.StorageClass, "-")
			if v.VMImage != nil {
				if v.VMImage.Name != "" {
					scCell += fmt.Sprintf(" → VMImage `%s/%s`", v.VMImage.Namespace, v.VMImage.DisplayName)
				} else if v.VMImage.BackingImage != "" {
					scCell += fmt.Sprintf(" (backingImage: `%s`)", v.VMImage.BackingImage)
				}
			}
			var details []string
			if v.AccessMode != "" {
				details = append(details, strings.ToUpper(v.AccessMode))
			}
			if v.DataEngine != "" {
				details = append(details, "engine="+v.DataEngine)
			}
			if v.DataLocality != "" {
				details = append(details, "locality="+v.DataLocality)
			}
			if v.Migratable != nil {
				details = append(details, fmt.Sprintf("migratable=%v", *v.Migratable))
			}
			if len(v.Replicas) > 0 {
				details = append(details, fmt.Sprintf("replicas=%d", len(v.Replicas)))
			}
			detailStr := "-"
			if len(details) > 0 {
				detailStr = strings.Join(details, ", ")
			}
			fmt.Fprintf(b, "| `%s` | %s | %s | %s | `%s` | %s | %s | `%s` |\n",
				v.DiskName, v.SourceType, pvcCell, scCell,
				defaultString(v.LonghornVolumeName, "-"), lhState, detailStr, defaultString(v.CurrentNodeID, "-"))
		}
	}

	if len(vmData.Pods) > 0 {
		b.WriteString("\n### virt-launcher Pods\n\n")
		b.WriteString("| Pod | Phase | Ready | Restarts | Node | Pod IP |\n")
		b.WriteString("| --- | --- | --- | ---: | --- | --- |\n")
		for _, p := range vmData.Pods {
			fmt.Fprintf(b, "| `%s` | %s | %s | %d | `%s` | `%s` |\n",
				p.Name, p.Phase, p.ReadyCount, p.Restarts, defaultString(p.NodeName, "-"), defaultString(p.PodIP, "-"))
		}
	}

	if len(vmData.Migrations) > 0 {
		b.WriteString("\n### Live Migrations\n\n")
		b.WriteString("| Migration | Phase | Source → Target | Failure Reason |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, m := range vmData.Migrations {
			fmt.Fprintf(b, "| `%s` | %s | `%s` → `%s` | %s |\n",
				m.Name, m.Phase, defaultString(m.SourceNode, "-"), defaultString(m.TargetNode, "-"), defaultString(m.FailureReason, "-"))
		}
	}

	if len(vmData.Networks) > 0 {
		b.WriteString("\n### Networks\n\n")
		b.WriteString("| Name | Type | Multus NAD | Bridge / VLAN | IP | MAC |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, n := range vmData.Networks {
			bridgeVlan := defaultString(n.Bridge, "-")
			if n.VlanID != nil {
				bridgeVlan = fmt.Sprintf("%s (VLAN %d)", bridgeVlan, *n.VlanID)
			}
			nadLabel := defaultString(n.MultusNetworkName, "-")
			if n.NADStatus == "not_collected" {
				nadLabel += " (namespace not collected)"
			} else if n.NADStatus == "missing" {
				nadLabel += " (missing)"
			}
			fmt.Fprintf(b, "| `%s` | %s | `%s` | %s | `%s` | `%s` |\n",
				n.Name, n.Type, nadLabel, bridgeVlan,
				defaultString(n.IPAddress, "-"), defaultString(n.MAC, "-"))
		}
	}

	if len(vmData.Events) > 0 {
		b.WriteString("\n### Associated Events (Top 15)\n\n")
		limit := len(vmData.Events)
		if limit > 15 {
			limit = 15
		}
		for _, e := range vmData.Events[:limit] {
			fmt.Fprintf(b, "- `%s` [%s] **%s** `%s/%s` (x%d): %s\n",
				e.LastTimestamp, e.Type, e.Reason, e.InvolvedKind, e.InvolvedName, e.Count, e.Message)
		}
	}
}

func (st *StorageDiagnosticsData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Storage / Longhorn Summary\n\n")
	fmt.Fprintf(b, "- **Longhorn Nodes**: %d/%d ready\n", st.Summary.LonghornNodesReady, st.Summary.LonghornNodesTotal)
	fmt.Fprintf(b, "- **Disks**: %d total (%d unhealthy/high-usage)\n", st.Summary.DisksTotal, st.Summary.DisksUnhealthy)
	fmt.Fprintf(b, "- **Volumes**: %d total (%d healthy, %d degraded, %d faulted, %d detached)\n",
		st.Summary.VolumesTotal, st.Summary.VolumesHealthy, st.Summary.VolumesDegraded, st.Summary.VolumesFaulted, st.Summary.VolumesDetached)
	fmt.Fprintf(b, "- **Replicas**: %d total (%d failed)\n", st.Summary.ReplicasTotal, st.Summary.ReplicasFailed)
	fmt.Fprintf(b, "- **PVCs**: %d total (%d unbound)\n", st.Summary.PVCsTotal, st.Summary.PVCsUnbound)

	if len(st.Nodes) > 0 {
		b.WriteString("\n### Longhorn Node Disks\n\n")
		b.WriteString("| Node | Disk | Path | Ready | Schedulable | Used % |\n")
		b.WriteString("| --- | --- | --- | --- | --- | ---: |\n")
		for _, n := range st.Nodes {
			for _, d := range n.Disks {
				fmt.Fprintf(b, "| `%s` | `%s` | `%s` | %v | %v | %.1f%% |\n",
					n.Name, d.DiskName, d.Path, d.Ready, d.Schedulable, d.UsedPercent)
			}
		}
	}

	if len(st.Volumes) > 0 {
		limit := min(30, len(st.Volumes))
		if len(st.Volumes) > limit {
			fmt.Fprintf(b, "\n### Longhorn Volumes (Showing %d of %d, unhealthy first)\n\n", limit, len(st.Volumes))
		} else {
			fmt.Fprintf(b, "\n### Longhorn Volumes (%d)\n\n", len(st.Volumes))
		}
		b.WriteString("| Volume | State | Robustness | Replicas (Run/Spec) | Node | PVC | VM |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, v := range st.Volumes[:limit] {
			pvc := "-"
			if v.PVCName != "" {
				pvc = fmt.Sprintf("%s/%s", v.PVCNamespace, v.PVCName)
			}
			vm := "-"
			if v.VMName != "" {
				vm = fmt.Sprintf("%s/%s", v.VMNamespace, v.VMName)
			}
			fmt.Fprintf(b, "| `%s` | %s | %s | %d/%d | `%s` | `%s` | `%s` |\n",
				v.Name, v.State, v.Robustness, v.RunningReplicas, v.NumberOfReplicas, defaultString(v.CurrentNodeID, "-"), pvc, vm)
		}
	}

	if len(st.FailedReplicas) > 0 {
		b.WriteString("\n### Failed / Mismatched Replicas\n\n")
		b.WriteString("| Replica | Volume | Node | Desire → Current | Instance Manager | Failed At |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, r := range st.FailedReplicas {
			fmt.Fprintf(b, "| `%s` | `%s` | `%s` | %s → %s | `%s` | `%s` |\n",
				r.Name, r.VolumeName, defaultString(r.NodeID, "-"),
				defaultString(r.DesireState, "-"), r.CurrentState,
				defaultString(r.InstanceManagerName, "-"), defaultString(r.FailedAt, "-"))
		}
	}

	if len(st.UnboundPVCs) > 0 {
		b.WriteString("\n### Unbound PVCs\n\n")
		b.WriteString("| Namespace | PVC | Phase | StorageClass |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, p := range st.UnboundPVCs {
			fmt.Fprintf(b, "| `%s` | `%s` | %s | `%s` |\n",
				p.Namespace, p.Name, p.Phase, defaultString(p.StorageClass, "-"))
		}
	}
}

func (up *UpgradeDiagnosticsData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Upgrade Summary\n\n")
	fmt.Fprintf(b, "- **Upgrades**: %d total (%d failed, %d active)\n", up.Summary.UpgradesTotal, up.Summary.UpgradesFailed, up.Summary.UpgradesActive)
	fmt.Fprintf(b, "- **SUC Plans**: %d | **Upgrade Jobs**: %d (%d failed)\n", up.Summary.PlansTotal, up.Summary.JobsTotal, up.Summary.JobsFailed)

	for _, u := range up.Upgrades {
		fmt.Fprintf(b, "\n### Upgrade `%s/%s` (%s → %s | State: `%s`)\n\n",
			u.Namespace, u.Name, defaultString(u.PreviousVersion, "?"), u.TargetVersion, u.State)
		if len(u.NodeStatuses) > 0 {
			b.WriteString("| Node | Stage | Reason / Message |\n")
			b.WriteString("| --- | --- | --- |\n")
			for _, ns := range u.NodeStatuses {
				fmt.Fprintf(b, "| `%s` | %s | %s |\n", ns.NodeName, ns.State, defaultString(ns.Message, defaultString(ns.Reason, "-")))
			}
		}
	}

	if len(up.ManagedCharts) > 0 {
		b.WriteString("\n### ManagedCharts (fleet-local)\n\n")
		b.WriteString("| ManagedChart | Ready | Summary | Non-Ready Details |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, mc := range up.ManagedCharts {
			detail := defaultString(mc.Message, "-")
			if len(mc.NonReadyResources) > 0 {
				nr := mc.NonReadyResources[0]
				detail = fmt.Sprintf("%s/%s: %s", nr.Kind, nr.Name, nr.Message)
			}
			fmt.Fprintf(b, "| `%s` | %v | %d/%d | %s |\n",
				mc.Name, mc.Ready, mc.ReadyCount, mc.DesiredReady, detail)
		}
	}

	if len(up.UpgradeV2Plans) > 0 {
		b.WriteString("\n### Upgrade V2 Plans\n\n")
		b.WriteString("| Plan | Target Version | Phase |\n")
		b.WriteString("| --- | --- | --- |\n")
		for _, p := range up.UpgradeV2Plans {
			fmt.Fprintf(b, "| `%s/%s` | `%s` | %s |\n", p.Namespace, p.Name, p.Version, defaultString(p.CurrentPhase, "-"))
		}
	}

	if len(up.Jobs) > 0 {
		b.WriteString("\n### Upgrade Jobs\n\n")
		b.WriteString("| Namespace | Job | Status | Succeeded | Failed | Active |\n")
		b.WriteString("| --- | --- | --- | ---: | ---: | ---: |\n")
		for _, j := range up.Jobs {
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %d | %d | %d |\n",
				j.Namespace, j.Name, j.Status, j.Succeeded, j.Failed, j.Active)
		}
	}

	if len(up.UpgradeLogFiles) > 0 {
		b.WriteString("\n### Bundle Upgrade Log Files\n\n")
		for _, f := range up.UpgradeLogFiles {
			fmt.Fprintf(b, "- `%s`\n", f)
		}
	}
}

func (net *NetworkDiagnosticsData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Network / VLAN Summary\n\n")
	fmt.Fprintf(b, "- **Nodes**: %d | **ClusterNetworks**: %d | **VlanConfigs**: %d\n",
		net.Summary.NodesTotal, net.Summary.ClusterNetworksTotal, net.Summary.VlanConfigsTotal)
	fmt.Fprintf(b, "- **VlanStatuses**: %d (%d not ready) | **NADs**: %d (%d invalid)\n",
		net.Summary.VlanStatusesTotal, net.Summary.VlanStatusesNotReady, net.Summary.NADsTotal, net.Summary.NADsInvalid)

	if len(net.VlanStatuses) > 0 {
		b.WriteString("\n### VlanStatuses\n\n")
		b.WriteString("| ClusterNetwork | Node | VlanConfig | Ready | Message |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, vs := range net.VlanStatuses {
			fmt.Fprintf(b, "| `%s` | `%s` | `%s` | %v | %s |\n",
				vs.ClusterNetwork, vs.Node, defaultString(vs.VlanConfig, "-"), vs.Ready, defaultString(vs.Message, "-"))
		}
	}

	if len(net.NADs) > 0 {
		b.WriteString("\n### NetworkAttachmentDefinitions (NADs)\n\n")
		b.WriteString("| Namespace | Name | ClusterNetwork | Bridge | VLAN | Config |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, n := range net.NADs {
			vlan := "-"
			if n.VlanID != nil {
				vlan = fmt.Sprintf("%d", *n.VlanID)
			}
			cfgCell := "-"
			if n.Config != "" {
				sanitized := strings.ReplaceAll(strings.ReplaceAll(n.Config, "\n", " "), "|", "\\|")
				cfgCell = fmt.Sprintf("`%s`", sanitized)
			}
			fmt.Fprintf(b, "| `%s` | `%s` | `%s` | `%s` | %s | %s |\n",
				n.Namespace, n.Name, defaultString(n.ClusterNetwork, "-"), defaultString(n.Bridge, "-"), vlan, cfgCell)
		}
	}
}

func (d *DrainDiagnosticsData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Node Drain / Maintenance Blocker Summary\n\n")
	fmt.Fprintf(b, "- **Cordoned/Draining Nodes**: %d | **Potential Last-Replica Risks**: %d | **Zero-Disruption PDBs**: %d | **Active Migrations**: %d | **Pods on Selected Nodes**: %d\n",
		d.Summary.NodesDrainingOrCordoned, d.Summary.LastReplicaBlockers, d.Summary.BlockingPDBs, d.Summary.StuckMigrations, d.Summary.UnevictedPods)
	if !d.LastReplicaCheck.Complete {
		fmt.Fprintf(b, "\n- **Last-replica check incomplete**: %s\n", strings.Join(d.LastReplicaCheck.Reasons, "; "))
	}
	if !d.PDBCheck.Complete {
		fmt.Fprintf(b, "- **PDB matching incomplete**: %s\n", strings.Join(d.PDBCheck.Reasons, "; "))
	}

	if len(d.LastReplicaBlockers) > 0 {
		b.WriteString("\n### Potential Last-Replica Risks\n\n")
		b.WriteString("Only running, non-failed replicas with a node are counted; verify Longhorn health independently.\n\n")
		b.WriteString("| Node | On Target Node | VM | PVC | Longhorn Volume |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, r := range d.LastReplicaBlockers {
			fmt.Fprintf(b, "| `%s` | %v | `%s/%s` | `%s` | `%s` |\n", r.NodeName, r.OnTargetNode, r.VMNamespace, r.VMName, r.PVCName, r.LonghornVolume)
		}
	}

	if len(d.BlockingPDBs) > 0 {
		b.WriteString("\n### Zero-Disruption PDBs\n\n")
		b.WriteString("| Namespace | PDB | Healthy / Desired | Expected | Matching nodes | Selected/draining nodes |\n")
		b.WriteString("| --- | --- | --- | ---: | --- | --- |\n")
		for _, p := range d.BlockingPDBs {
			fmt.Fprintf(b, "| `%s` | `%s` | %d / %d | %d | %s | %s |\n",
				p.Namespace, p.Name, p.CurrentHealthy, p.DesiredHealthy, p.ExpectedPods,
				defaultString(strings.Join(p.MatchingNodes, ", "), "-"), defaultString(strings.Join(p.TargetNodes, ", "), "-"))
		}
	}

	if len(d.StuckMigrations) > 0 {
		b.WriteString("\n### Active / Stuck Migrations\n\n")
		b.WriteString("| Migration | VM | Phase | Source → Target |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, m := range d.StuckMigrations {
			fmt.Fprintf(b, "| `%s/%s` | `%s` | %s | `%s` → `%s` |\n", m.Namespace, m.Name, m.VMIName, m.Phase, defaultString(m.SourceNode, "-"), defaultString(m.TargetNode, "-"))
		}
	}

	if len(d.UnevictedPods) > 0 {
		limit := min(50, len(d.UnevictedPods))
		if len(d.UnevictedPods) > limit {
			fmt.Fprintf(b, "\n### Pods on Selected Nodes (Showing %d of %d)\n\n", limit, len(d.UnevictedPods))
		} else {
			fmt.Fprintf(b, "\n### Pods on Selected Nodes (%d)\n\n", len(d.UnevictedPods))
		}
		b.WriteString("| Node | Namespace | Pod | Owner | Phase |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, p := range d.UnevictedPods[:limit] {
			fmt.Fprintf(b, "| `%s` | `%s` | `%s` | %s | %s |\n",
				defaultString(p.NodeName, "-"), p.Namespace, p.Name, defaultString(p.OwnerKind, "-"), defaultString(p.Phase, "-"))
		}
	}
}

func (l *LogScannerData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Raw Bundle Log Scan\n\n")
	fmt.Fprintf(b, "- **Scope**: `%s` | **Query**: `%s` | **Files Scanned**: %d | **Matches**: %d in %d files\n",
		l.Scope, defaultString(l.Query, "<default error signatures>"), l.Summary.FilesScanned, l.Summary.TotalMatches, l.Summary.FilesMatched)
	var filters []string
	if l.NodeFilter != "" {
		filters = append(filters, fmt.Sprintf("node=`%s`", l.NodeFilter))
	}
	if l.NamespaceFilter != "" {
		filters = append(filters, fmt.Sprintf("namespace=`%s`", l.NamespaceFilter))
	}
	if l.PodFilter != "" {
		filters = append(filters, fmt.Sprintf("pod=`%s`", l.PodFilter))
	}
	if len(filters) > 0 {
		fmt.Fprintf(b, "- **Filters**: %s\n", strings.Join(filters, ", "))
	}

	for _, m := range l.Matches {
		fmt.Fprintf(b, "\n### `%s` (%d matches)\n\n```text\n", m.RelativePath, m.TotalMatches)
		for _, line := range m.Lines {
			fmt.Fprintf(b, "L%d: %s\n", line.LineNumber, line.Text)
		}
		b.WriteString("```\n")
	}
}

// FormatLogContentMarkdown renders a LogContentResult into Markdown for MCP and REST ?format=markdown.
func FormatLogContentMarkdown(workspace, versionID string, res *LogContentResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Log Content: `%s` (%s / %s)\n\n", res.Path, workspace, versionID)
	if res.StartLine > 0 && res.EndLine > 0 {
		if res.TotalLines > 0 {
			fmt.Fprintf(&b, "- **Mode**: `%s` | **Lines**: %d–%d of %d\n\n", res.Mode, res.StartLine, res.EndLine, res.TotalLines)
		} else {
			fmt.Fprintf(&b, "- **Mode**: `%s` | **Lines**: %d–%d\n\n", res.Mode, res.StartLine, res.EndLine)
		}
	} else {
		fmt.Fprintf(&b, "- **Mode**: `%s`\n\n", res.Mode)
	}
	fmt.Fprintf(&b, "```text\n%s\n```\n", strings.TrimRight(res.Content, "\n"))
	return b.String()
}

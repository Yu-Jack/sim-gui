package overview

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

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
	fmt.Fprintf(b, "- **VirtualMachines**: %d total (%d running, %d stopped, %d abnormal",
		ov.Summary.VMsTotal, ov.Summary.VMsRunning, ov.Summary.VMsStopped, ov.Summary.VMsAbnormal)
	if ov.Summary.VMsShouldBeRunning > 0 {
		fmt.Fprintf(b, ", of which %d are Stopped but should be running per runStrategy", ov.Summary.VMsShouldBeRunning)
	}
	b.WriteString(")\n")
	if ov.Summary.SimArtifactEvents > 0 {
		fmt.Fprintf(b, "- **Warning Events**: %d (%d newer than bundle creation excluded as simulator artifacts)\n",
			ov.Summary.WarningEventsTotal, ov.Summary.SimArtifactEvents)
	} else {
		fmt.Fprintf(b, "- **Warning Events**: %d\n", ov.Summary.WarningEventsTotal)
	}

	if len(ov.Nodes) > 0 {
		b.WriteString("\n### Nodes\n\n")
		b.WriteString("| Node | Status | Schedulable | Roles | Kubelet | OS Image | Kernel | Pressures |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- | --- |\n")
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
			fmt.Fprintf(b, "| `%s` | %s | %s | %s | `%s` | %s | `%s` | %s |\n",
				n.Name, status, sched, roles, n.KubeletVersion,
				common.DefaultString(n.OSImage, "-"), common.DefaultString(n.KernelVersion, "-"), pressures)
		}
	}

	if len(ov.UnhealthyPods) > 0 {
		b.WriteString("\n### Unhealthy Pods\n\n")
		b.WriteString("| Namespace | Pod | Phase | Reason | Restarts | Last Restart | Node |\n")
		b.WriteString("| --- | --- | --- | --- | ---: | --- | --- |\n")
		for _, p := range ov.UnhealthyPods {
			last := "-"
			if p.LastRestartAt != "" {
				last = p.LastRestartAt
				if p.LastRestartAge != "" {
					last += " (" + p.LastRestartAge + ")"
				}
				if p.LastRestartReason != "" {
					last += " " + p.LastRestartReason
				}
			}
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %s | %d | %s | `%s` |\n",
				p.Namespace, p.Name, p.Phase, p.Reason, p.Restarts, last, p.NodeName)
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
		b.WriteString("| Namespace | VM | PrintableStatus | RunStrategy | Ready | Not Ready Since | Reason |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- | --- |\n")
		for _, vm := range ov.AbnormalVMs {
			status := vm.PrintableStatus
			if vm.ShouldBeRunning {
				status += " (should run)"
			}
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %s | %v | %s | %s |\n",
				vm.Namespace, vm.Name, status, common.DefaultString(vm.RunStrategy, "-"), vm.Ready,
				common.DefaultString(vm.NotReadySince, "-"), vm.Reason)
		}
	}

	if len(ov.Upgrades) > 0 {
		b.WriteString("\n### Harvester Upgrades\n\n")
		b.WriteString("| Name | Version | State | Message |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		// Upgrades are sorted newest target version first. Older upgrades that
		// completed are routine history; keep them in JSON but not in Markdown.
		hidden := 0
		for i, u := range ov.Upgrades {
			if i > 0 && u.Completed && !u.Failed {
				hidden++
				continue
			}
			fmt.Fprintf(b, "| `%s` | `%s` | %s | %s |\n",
				u.Name, u.Version, u.State, u.Message)
		}
		if hidden > 0 {
			fmt.Fprintf(b, "\n_%d older succeeded upgrades hidden (see JSON `data.upgrades`)._\n", hidden)
		}
	}

	if len(ov.CPUModels) > 0 {
		b.WriteString("\n### CPU Model Compatibility\n\n")
		b.WriteString("| CPU Model | Source | Supported Nodes | Unsupported Nodes | VMs |\n")
		b.WriteString("| --- | --- | --- | --- | --- |\n")
		for _, c := range ov.CPUModels {
			source := "VM spec"
			if c.IsDefault {
				source = "KubeVirt default"
			}
			total := len(c.SupportedNodes) + len(c.UnsupportedNodes)
			unsupported := "-"
			if len(c.UnsupportedNodes) > 0 {
				unsupported = strings.Join(c.UnsupportedNodes, ", ")
			}
			fmt.Fprintf(b, "| `%s` | %s | %d/%d | %s | %d |\n",
				c.Model, source, len(c.SupportedNodes), total, unsupported, c.VMs)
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

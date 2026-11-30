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
	}

	if ov, ok := report.Data.(*OverviewData); ok && ov != nil {
		writeOverviewMarkdown(&b, ov)
	}

	b.WriteString("\n## Findings\n\n")
	if len(report.Findings) == 0 {
		b.WriteString("No issues detected.\n")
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

func writeOverviewMarkdown(b *strings.Builder, ov *OverviewData) {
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

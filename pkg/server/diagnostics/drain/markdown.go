package drain

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
)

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
				common.DefaultString(strings.Join(p.MatchingNodes, ", "), "-"), common.DefaultString(strings.Join(p.TargetNodes, ", "), "-"))
		}
	}

	if len(d.StuckMigrations) > 0 {
		b.WriteString("\n### Active / Stuck Migrations\n\n")
		b.WriteString("| Migration | VM | Phase | Source → Target |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, m := range d.StuckMigrations {
			fmt.Fprintf(b, "| `%s/%s` | `%s` | %s | `%s` → `%s` |\n", m.Namespace, m.Name, m.VMIName, m.Phase, common.DefaultString(m.SourceNode, "-"), common.DefaultString(m.TargetNode, "-"))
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
				common.DefaultString(p.NodeName, "-"), p.Namespace, p.Name, common.DefaultString(p.OwnerKind, "-"), common.DefaultString(p.Phase, "-"))
		}
	}
}

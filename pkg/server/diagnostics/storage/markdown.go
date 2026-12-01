package storage

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
)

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
				v.Name, v.State, v.Robustness, v.RunningReplicas, v.NumberOfReplicas, common.DefaultString(v.CurrentNodeID, "-"), pvc, vm)
		}
	}

	if len(st.FailedReplicas) > 0 {
		b.WriteString("\n### Failed / Mismatched Replicas\n\n")
		b.WriteString("| Replica | Volume | Node | Desire → Current | Instance Manager | Failed At |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, r := range st.FailedReplicas {
			fmt.Fprintf(b, "| `%s` | `%s` | `%s` | %s → %s | `%s` | `%s` |\n",
				r.Name, r.VolumeName, common.DefaultString(r.NodeID, "-"),
				common.DefaultString(r.DesireState, "-"), r.CurrentState,
				common.DefaultString(r.InstanceManagerName, "-"), common.DefaultString(r.FailedAt, "-"))
		}
	}

	if len(st.UnboundPVCs) > 0 {
		b.WriteString("\n### Unbound PVCs\n\n")
		b.WriteString("| Namespace | PVC | Phase | StorageClass |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, p := range st.UnboundPVCs {
			fmt.Fprintf(b, "| `%s` | `%s` | %s | `%s` |\n",
				p.Namespace, p.Name, p.Phase, common.DefaultString(p.StorageClass, "-"))
		}
	}
}

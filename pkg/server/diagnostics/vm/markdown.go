package vm

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
)

func (vmData *VMInspectorData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## VM Summary\n\n")
	fmt.Fprintf(b, "- **VM**: `%s/%s` | **Status**: `%s` | **Ready**: `%v`\n",
		vmData.VM.Namespace, vmData.VM.Name, vmData.VM.PrintableStatus, vmData.VM.Ready)
	if vmData.VM.CPUCores > 0 || vmData.VM.Memory != "" {
		fmt.Fprintf(b, "- **Compute**: %d vCPU / %s memory", vmData.VM.CPUCores, common.DefaultString(vmData.VM.Memory, "-"))
		if vmData.VM.EvictionStrategy != "" {
			fmt.Fprintf(b, " | **EvictionStrategy**: `%s`", vmData.VM.EvictionStrategy)
		}
		b.WriteString("\n")
	}
	if vmData.KubeVirtConfig != nil {
		cpuModel := common.DefaultString(vmData.KubeVirtConfig.CPUModel, "<not set>")
		fmt.Fprintf(b, "- **KubeVirt Config**: cpuModel=`%s`\n", cpuModel)
	}
	if vmData.VMI.Exists {
		fmt.Fprintf(b, "- **VMI**: phase=`%s`, node=`%s`", vmData.VMI.Phase, common.DefaultString(vmData.VMI.NodeName, "-"))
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
			pvcCell := common.DefaultString(v.PVCName, "-")
			if v.PVCPhase != "" {
				pvcCell = fmt.Sprintf("`%s` (%s)", v.PVCName, v.PVCPhase)
			}
			scCell := common.DefaultString(v.StorageClass, "-")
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
				common.DefaultString(v.LonghornVolumeName, "-"), lhState, detailStr, common.DefaultString(v.CurrentNodeID, "-"))
		}
	}

	if len(vmData.Pods) > 0 {
		b.WriteString("\n### virt-launcher Pods\n\n")
		b.WriteString("| Pod | Phase | Ready | Restarts | Node | Pod IP |\n")
		b.WriteString("| --- | --- | --- | ---: | --- | --- |\n")
		for _, p := range vmData.Pods {
			fmt.Fprintf(b, "| `%s` | %s | %s | %d | `%s` | `%s` |\n",
				p.Name, p.Phase, p.ReadyCount, p.Restarts, common.DefaultString(p.NodeName, "-"), common.DefaultString(p.PodIP, "-"))
		}
	}

	if len(vmData.Migrations) > 0 {
		b.WriteString("\n### Live Migrations\n\n")
		b.WriteString("| Migration | Phase | Source → Target | Failure Reason |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, m := range vmData.Migrations {
			fmt.Fprintf(b, "| `%s` | %s | `%s` → `%s` | %s |\n",
				m.Name, m.Phase, common.DefaultString(m.SourceNode, "-"), common.DefaultString(m.TargetNode, "-"), common.DefaultString(m.FailureReason, "-"))
		}
	}

	if len(vmData.Networks) > 0 {
		b.WriteString("\n### Networks\n\n")
		b.WriteString("| Name | Type | Multus NAD | Bridge / VLAN | IP | MAC |\n")
		b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
		for _, n := range vmData.Networks {
			bridgeVlan := common.DefaultString(n.Bridge, "-")
			if n.VlanID != nil {
				bridgeVlan = fmt.Sprintf("%s (VLAN %d)", bridgeVlan, *n.VlanID)
			}
			nadLabel := common.DefaultString(n.MultusNetworkName, "-")
			if n.NADStatus == "not_collected" {
				nadLabel += " (namespace not collected)"
			} else if n.NADStatus == "missing" {
				nadLabel += " (missing)"
			}
			fmt.Fprintf(b, "| `%s` | %s | `%s` | %s | `%s` | `%s` |\n",
				n.Name, n.Type, nadLabel, bridgeVlan,
				common.DefaultString(n.IPAddress, "-"), common.DefaultString(n.MAC, "-"))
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

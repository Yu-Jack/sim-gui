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

	for _, s := range vmData.Scheduling {
		fmt.Fprintf(b, "\n### Scheduling Analysis: `%s`\n\n", s.PodName)
		if len(s.BlockingOnAllNodes) > 0 {
			reasons := make([]string, 0, len(s.BlockingOnAllNodes))
			for _, m := range s.BlockingOnAllNodes {
				reasons = append(reasons, "`"+m.String()+"`")
			}
			fmt.Fprintf(b, "- **Blocking on every node**: %s\n\n", strings.Join(reasons, ", "))
		}
		b.WriteString("| Node | Fits | Unsatisfied Constraints | Ignored Taints |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, n := range s.Nodes {
			reasons := make([]string, 0, len(n.Mismatches))
			for _, m := range n.Mismatches {
				reasons = append(reasons, "`"+m.String()+"`")
			}
			fits := "no"
			if n.Fits {
				fits = "yes"
			}
			ignored := "-"
			if len(n.IgnoredTaints) > 0 {
				ignored = "`" + strings.Join(n.IgnoredTaints, "`, `") + "` (node Ready)"
			}
			fmt.Fprintf(b, "| `%s` | %s | %s | %s |\n", n.NodeName, fits, common.DefaultString(strings.Join(reasons, "<br>"), "-"), ignored)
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

	if len(vmData.HostDevices) > 0 {
		b.WriteString("\n### Host Devices & Passthrough Chains\n\n")
		for _, d := range vmData.HostDevices {
			permittedStr := "unknown"
			if d.PermittedInKubeVirt != nil {
				if *d.PermittedInKubeVirt {
					permittedStr = "permitted"
					if d.PermittedVendorSelector != "" {
						permittedStr += " (" + d.PermittedVendorSelector + ")"
					}
				} else {
					permittedStr = "NOT permitted"
				}
			}
			fmt.Fprintf(b, "- **%s** `%s` (resource: `%s`, KubeVirt: %s)", d.SpecType, d.SpecName, d.DeviceName, permittedStr)
			if len(d.AllocatedDevices) > 0 {
				matchLabel := "differs from spec (pooled)"
				if d.AllocationMatchesSpec != nil && *d.AllocationMatchesSpec {
					matchLabel = "matches spec"
				}
				fmt.Fprintf(b, " | **Allocated**: `%s` (%s)", strings.Join(d.AllocatedDevices, "`, `"), matchLabel)
			}
			b.WriteString("\n")
			if d.SpecChain != nil {
				fmt.Fprintf(b, "  - **Spec Requested** (`%s`): %s\n", d.SpecChain.Kind, formatDeviceChainMarkdown(d.SpecChain))
			}
			for i := range d.AllocatedChains {
				ac := &d.AllocatedChains[i]
				if d.SpecChain != nil && ac.Name == d.SpecChain.Name {
					continue
				}
				fmt.Fprintf(b, "  - **Actual Allocated** (`%s`): %s\n", ac.Kind, formatDeviceChainMarkdown(ac))
			}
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

func formatDeviceChainMarkdown(node *VMDeviceChainNode) string {
	var parts []string
	if node.SRIOVGPU != nil {
		if node.SRIOVGPU.Missing {
			parts = append(parts, fmt.Sprintf("SRIOVGPUDevice `%s` (MISSING)", node.SRIOVGPU.Name))
		} else {
			parts = append(parts, fmt.Sprintf("SRIOVGPUDevice `%s` (%s, enabled=%v, VFs=%d)", node.SRIOVGPU.Name, node.SRIOVGPU.Address, node.SRIOVGPU.Enabled, node.SRIOVGPU.VFCount))
		}
	}
	if node.SRIOVNetwork != nil {
		if node.SRIOVNetwork.Missing {
			parts = append(parts, fmt.Sprintf("SRIOVNetworkDevice `%s` (MISSING)", node.SRIOVNetwork.Name))
		} else {
			iface := node.SRIOVNetwork.InterfaceName
			if iface != "" {
				iface += ", "
			}
			parts = append(parts, fmt.Sprintf("SRIOVNetworkDevice `%s` (%s%s, numVFs=%d, status=%s)", node.SRIOVNetwork.Name, iface, node.SRIOVNetwork.Address, node.SRIOVNetwork.NumVFs, common.DefaultString(node.SRIOVNetwork.Status, "-")))
		}
	}
	if node.VGPU != nil {
		if node.VGPU.Missing {
			parts = append(parts, fmt.Sprintf("VGPUDevice `%s` (MISSING)", node.VGPU.Name))
		} else {
			parts = append(parts, fmt.Sprintf("VGPUDevice `%s` (type=%s, status=%s, uuid=%s)", node.VGPU.Name, common.DefaultString(node.VGPU.ConfiguredVGPUTypeName, node.VGPU.VGPUTypeName), common.DefaultString(node.VGPU.VGPUStatus, "-"), common.DefaultString(node.VGPU.UUID, "-")))
		}
	}
	if node.PCIDevice != nil {
		if node.PCIDevice.Missing {
			parts = append(parts, fmt.Sprintf("PCIDevice `%s` (MISSING)", node.PCIDevice.Name))
		} else {
			parts = append(parts, fmt.Sprintf("PCIDevice `%s` (%s, iommu=%s, driver=%s)", node.PCIDevice.Name, node.PCIDevice.Address, common.DefaultString(node.PCIDevice.IOMMUGroup, "-"), common.DefaultString(node.PCIDevice.KernelDriverInUse, "-")))
		}
	}
	if node.PCIDeviceClaim != nil {
		if node.PCIDeviceClaim.Missing {
			parts = append(parts, fmt.Sprintf("PCIDeviceClaim `%s` (MISSING)", node.PCIDeviceClaim.Name))
		} else {
			parts = append(parts, fmt.Sprintf("PCIDeviceClaim `%s` (passthrough=%v)", node.PCIDeviceClaim.Name, node.PCIDeviceClaim.PassthroughEnabled))
		}
	}
	if node.USBDevice != nil {
		if node.USBDevice.Missing {
			parts = append(parts, fmt.Sprintf("USBDevice `%s` (MISSING)", node.USBDevice.Name))
		} else {
			parts = append(parts, fmt.Sprintf("USBDevice `%s` (%s:%s, enabled=%v, status=%s)", node.USBDevice.Name, node.USBDevice.VendorID, node.USBDevice.ProductID, node.USBDevice.Enabled, common.DefaultString(node.USBDevice.Status, "ok")))
		}
	}
	if node.USBDeviceClaim != nil {
		if node.USBDeviceClaim.Missing {
			parts = append(parts, fmt.Sprintf("USBDeviceClaim `%s` (MISSING)", node.USBDeviceClaim.Name))
		} else {
			parts = append(parts, fmt.Sprintf("USBDeviceClaim `%s` (user=%s)", node.USBDeviceClaim.Name, common.DefaultString(node.USBDeviceClaim.UserName, "-")))
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("`%s` (no device CRDs found)", node.Name)
	}
	return strings.Join(parts, " → ")
}

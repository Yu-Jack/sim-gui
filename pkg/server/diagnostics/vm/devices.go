package vm

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

type permittedDeviceEntry struct {
	VendorSelector           string
	ExternalResourceProvider bool
}

type permittedHostDevicesIndex struct {
	Loaded          bool
	PCI             map[string]permittedDeviceEntry
	MediatedDevices map[string]permittedDeviceEntry
	USB             map[string]permittedDeviceEntry
}

type deviceCRDCache struct {
	pciDevices     map[string]common.PCIDeviceResource
	pciClaims      map[string]common.PCIDeviceClaimResource
	sriovGPUs      map[string]common.SRIOVGPUDeviceResource
	vgpuToSRIOVGPU map[string]string
	vgpus          map[string]common.VGPUDeviceResource
	sriovNetworks  map[string]common.SRIOVNetworkDeviceResource
	vfToSRIOVNet   map[string]string
	usbDevices     map[string]common.USBDeviceResource
	usbClaims      map[string]common.USBDeviceClaimResource
}

func linkVMHostDevices(
	exec executor.Executor,
	devSpecs rawVMDeviceSpecs,
	kvConfigRaw string,
	data *VMInspectorData,
	report *common.DiagnosticReport,
) {
	if len(devSpecs.HostDevices) == 0 && len(devSpecs.GPUs) == 0 {
		return
	}

	var (
		pciDevsRes   common.KubectlResult
		pciClaimsRes common.KubectlResult
		sriovGPURes  common.KubectlResult
		vgpuRes      common.KubectlResult
		sriovNetRes  common.KubectlResult
		usbDevsRes   common.KubectlResult
		usbClaimsRes common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&pciDevsRes, "get", "pcidevices.devices.harvesterhci.io", "-o", "json")
	batch.Run(&pciClaimsRes, "get", "pcideviceclaims.devices.harvesterhci.io", "-o", "json")
	batch.Run(&sriovGPURes, "get", "sriovgpudevices.devices.harvesterhci.io", "-o", "json")
	batch.Run(&vgpuRes, "get", "vgpudevices.devices.harvesterhci.io", "-o", "json")
	batch.Run(&sriovNetRes, "get", "sriovnetworkdevices.devices.harvesterhci.io", "-o", "json")
	batch.Run(&usbDevsRes, "get", "usbdevices.devices.harvesterhci.io", "-o", "json")
	batch.Run(&usbClaimsRes, "get", "usbdeviceclaims.devices.harvesterhci.io", "-o", "json")
	batch.Wait()

	cache := buildDeviceCRDCache(pciDevsRes, pciClaimsRes, sriovGPURes, vgpuRes, sriovNetRes, usbDevsRes, usbClaimsRes)
	permitted := parsePermittedHostDevices(kvConfigRaw)
	alloc := parseDeviceAllocationDetails(devSpecs.DeviceAllocationRaw)

	// Track allocated devices per (specType, deviceName) so multiple entries sharing the same
	// resourceName get paired deterministically (exact match first, then remaining in order).
	hostAllocAssigned := assignAllocations(devSpecs.HostDevices, alloc.HostDevices)
	gpuAllocAssigned := assignAllocations(devSpecs.GPUs, alloc.GPUs)

	seenFindings := map[string]struct{}{}
	addFinding := func(f common.Finding) {
		key := f.Resource + "|" + f.Title
		if _, exists := seenFindings[key]; exists {
			return
		}
		seenFindings[key] = struct{}{}
		report.Findings = append(report.Findings, f)
	}

	processEntries := func(specType string, entries []common.RawVMDeviceSpec, allocatedByIdx [][]string) {
		for idx, entry := range entries {
			chain := VMHostDeviceChain{
				SpecType:   specType,
				SpecName:   entry.Name,
				DeviceName: entry.DeviceName,
			}

			// 1. Check KubeVirt permittedHostDevices
			if permitted.Loaded && entry.DeviceName != "" {
				var ok bool
				var pe permittedDeviceEntry
				if specType == "gpu" {
					pe, ok = permitted.MediatedDevices[entry.DeviceName]
					if !ok {
						pe, ok = permitted.PCI[entry.DeviceName]
					}
				} else {
					pe, ok = permitted.PCI[entry.DeviceName]
					if !ok {
						pe, ok = permitted.USB[entry.DeviceName]
					}
					if !ok {
						pe, ok = permitted.MediatedDevices[entry.DeviceName]
					}
				}
				chain.PermittedInKubeVirt = &ok
				chain.PermittedVendorSelector = pe.VendorSelector
				chain.ExternalResourceProvider = pe.ExternalResourceProvider
				if !ok {
					sev := common.SeverityWarning
					if data.VM.PrintableStatus != "Running" || !data.VM.Ready {
						sev = common.SeverityCritical
					}
					addFinding(common.Finding{
						Severity:   sev,
						Category:   "device",
						Resource:   fmt.Sprintf("vm/%s/%s", data.VM.Namespace, data.VM.Name),
						Title:      fmt.Sprintf("Host device resource %q is not permitted in KubeVirt", entry.DeviceName),
						Message:    fmt.Sprintf("VM references %s %q (deviceName=%s), which is not listed under KubeVirt spec.configuration.permittedHostDevices.", specType, entry.Name, entry.DeviceName),
						Suggestion: "Ensure the corresponding PCIDeviceClaim / USBDeviceClaim / VGPUDevice is enabled so pcidevices-controller registers it in KubeVirt.",
					})
				}
			}

			// 2. Resolve Spec Requested chain
			if entry.Name != "" {
				specNode := resolveDeviceChainNode(entry.Name, specType, cache)
				chain.SpecChain = &specNode
				checkDeviceChainFindings(&specNode, "spec", data, addFinding)
			}

			// 3. Resolve Actual Allocated chain(s) from harvesterhci.io/deviceAllocationDetails
			allocated := allocatedByIdx[idx]
			if len(allocated) > 0 {
				chain.AllocatedDevices = allocated
				matches := len(allocated) == 1 && allocated[0] == entry.Name
				chain.AllocationMatchesSpec = &matches
				for _, allocName := range allocated {
					allocNode := resolveDeviceChainNode(allocName, specType, cache)
					chain.AllocatedChains = append(chain.AllocatedChains, allocNode)
					if allocName != entry.Name {
						checkDeviceChainFindings(&allocNode, "allocated", data, addFinding)
					}
				}
			}

			data.HostDevices = append(data.HostDevices, chain)
		}
	}

	processEntries("hostDevice", devSpecs.HostDevices, hostAllocAssigned)
	processEntries("gpu", devSpecs.GPUs, gpuAllocAssigned)
}

func assignAllocations(entries []common.RawVMDeviceSpec, allocMap map[string][]string) [][]string {
	result := make([][]string, len(entries))
	if len(entries) == 0 || len(allocMap) == 0 {
		return result
	}

	// Copy pools per deviceName
	remaining := make(map[string][]string, len(allocMap))
	for k, v := range allocMap {
		cp := make([]string, len(v))
		copy(cp, v)
		remaining[k] = cp
	}

	// Count how many spec entries share each deviceName
	countByDev := make(map[string]int, len(entries))
	for _, e := range entries {
		countByDev[e.DeviceName]++
	}

	// Pass 1: exact match (specName present in allocated list for its deviceName)
	matched := make([]bool, len(entries))
	for i, e := range entries {
		pool := remaining[e.DeviceName]
		for j, allocName := range pool {
			if allocName == e.Name {
				result[i] = []string{allocName}
				remaining[e.DeviceName] = append(pool[:j], pool[j+1:]...)
				matched[i] = true
				break
			}
		}
	}

	// Pass 2: assign remaining allocated devices to unmatched entries of the same deviceName
	for i, e := range entries {
		if matched[i] {
			continue
		}
		pool := remaining[e.DeviceName]
		if len(pool) == 0 {
			continue
		}
		if countByDev[e.DeviceName] == 1 {
			result[i] = pool
			delete(remaining, e.DeviceName)
		} else {
			result[i] = []string{pool[0]}
			remaining[e.DeviceName] = pool[1:]
		}
	}

	return result
}

func buildDeviceCRDCache(
	pciDevsRes, pciClaimsRes, sriovGPURes, vgpuRes, sriovNetRes, usbDevsRes, usbClaimsRes common.KubectlResult,
) *deviceCRDCache {
	c := &deviceCRDCache{
		pciDevices:     map[string]common.PCIDeviceResource{},
		pciClaims:      map[string]common.PCIDeviceClaimResource{},
		sriovGPUs:      map[string]common.SRIOVGPUDeviceResource{},
		vgpuToSRIOVGPU: map[string]string{},
		vgpus:          map[string]common.VGPUDeviceResource{},
		sriovNetworks:  map[string]common.SRIOVNetworkDeviceResource{},
		vfToSRIOVNet:   map[string]string{},
		usbDevices:     map[string]common.USBDeviceResource{},
		usbClaims:      map[string]common.USBDeviceClaimResource{},
	}

	if pciDevsRes.Err == nil && strings.TrimSpace(pciDevsRes.Stdout) != "" {
		var list common.KubeList[common.PCIDeviceResource]
		if json.Unmarshal([]byte(pciDevsRes.Stdout), &list) == nil {
			for _, item := range list.Items {
				c.pciDevices[item.Metadata.Name] = item
			}
		}
	}

	if pciClaimsRes.Err == nil && strings.TrimSpace(pciClaimsRes.Stdout) != "" {
		var list common.KubeList[common.PCIDeviceClaimResource]
		if json.Unmarshal([]byte(pciClaimsRes.Stdout), &list) == nil {
			for _, item := range list.Items {
				c.pciClaims[item.Metadata.Name] = item
			}
		}
	}

	if sriovGPURes.Err == nil && strings.TrimSpace(sriovGPURes.Stdout) != "" {
		var list common.KubeList[common.SRIOVGPUDeviceResource]
		if json.Unmarshal([]byte(sriovGPURes.Stdout), &list) == nil {
			for _, item := range list.Items {
				c.sriovGPUs[item.Metadata.Name] = item
				for _, vgpuName := range item.Status.VGPUDevices {
					c.vgpuToSRIOVGPU[vgpuName] = item.Metadata.Name
				}
			}
		}
	}

	if vgpuRes.Err == nil && strings.TrimSpace(vgpuRes.Stdout) != "" {
		var list common.KubeList[common.VGPUDeviceResource]
		if json.Unmarshal([]byte(vgpuRes.Stdout), &list) == nil {
			for _, item := range list.Items {
				c.vgpus[item.Metadata.Name] = item
			}
		}
	}

	if sriovNetRes.Err == nil && strings.TrimSpace(sriovNetRes.Stdout) != "" {
		var list common.KubeList[common.SRIOVNetworkDeviceResource]
		if json.Unmarshal([]byte(sriovNetRes.Stdout), &list) == nil {
			for _, item := range list.Items {
				c.sriovNetworks[item.Metadata.Name] = item
				for _, vfName := range item.Status.VFPCIDevices {
					c.vfToSRIOVNet[vfName] = item.Metadata.Name
				}
			}
		}
	}

	if usbDevsRes.Err == nil && strings.TrimSpace(usbDevsRes.Stdout) != "" {
		var list common.KubeList[common.USBDeviceResource]
		if json.Unmarshal([]byte(usbDevsRes.Stdout), &list) == nil {
			for _, item := range list.Items {
				c.usbDevices[item.Metadata.Name] = item
			}
		}
	}

	if usbClaimsRes.Err == nil && strings.TrimSpace(usbClaimsRes.Stdout) != "" {
		var list common.KubeList[common.USBDeviceClaimResource]
		if json.Unmarshal([]byte(usbClaimsRes.Stdout), &list) == nil {
			for _, item := range list.Items {
				c.usbClaims[item.Metadata.Name] = item
			}
		}
	}

	return c
}

func parsePermittedHostDevices(kvConfigRaw string) permittedHostDevicesIndex {
	idx := permittedHostDevicesIndex{
		PCI:             map[string]permittedDeviceEntry{},
		MediatedDevices: map[string]permittedDeviceEntry{},
		USB:             map[string]permittedDeviceEntry{},
	}
	if strings.TrimSpace(kvConfigRaw) == "" {
		return idx
	}

	var kv common.KubeVirtResource
	if err := json.Unmarshal([]byte(kvConfigRaw), &kv); err != nil {
		return idx
	}

	idx.Loaded = true
	if kv.Spec.Configuration.PermittedHostDevices == nil {
		return idx
	}

	for _, d := range kv.Spec.Configuration.PermittedHostDevices.PciHostDevices {
		idx.PCI[d.ResourceName] = permittedDeviceEntry{
			VendorSelector:           d.PCIVendorSelector,
			ExternalResourceProvider: d.ExternalResourceProvider,
		}
	}
	for _, d := range kv.Spec.Configuration.PermittedHostDevices.MediatedDevices {
		idx.MediatedDevices[d.ResourceName] = permittedDeviceEntry{
			VendorSelector:           d.MDEVNameSelector,
			ExternalResourceProvider: d.ExternalResourceProvider,
		}
	}
	for _, d := range kv.Spec.Configuration.PermittedHostDevices.USB {
		idx.USB[d.ResourceName] = permittedDeviceEntry{
			ExternalResourceProvider: d.ExternalResourceProvider,
		}
	}

	return idx
}

func parseDeviceAllocationDetails(raw string) common.DeviceAllocationDetails {
	var details common.DeviceAllocationDetails
	if strings.TrimSpace(raw) == "" {
		return details
	}
	_ = json.Unmarshal([]byte(raw), &details)
	return details
}

func resolveDeviceChainNode(name, specType string, cache *deviceCRDCache) VMDeviceChainNode {
	node := VMDeviceChainNode{
		Name: name,
		Kind: "unknown",
	}

	// 1. USB Device / USBDeviceClaim check
	usbClaim, hasUSBClaim := cache.usbClaims[name]
	usbDev, hasUSBDev := cache.usbDevices[name]
	if !hasUSBDev && hasUSBClaim {
		for _, ref := range usbClaim.Metadata.OwnerReferences {
			if ref.Kind == "USBDevice" {
				if d, ok := cache.usbDevices[ref.Name]; ok {
					usbDev = d
					hasUSBDev = true
				}
				break
			}
		}
	}
	if hasUSBClaim || hasUSBDev {
		node.Kind = "usb"
		if hasUSBDev {
			node.USBDevice = &VMDeviceUSBInfo{
				Name:         usbDev.Metadata.Name,
				NodeName:     usbDev.Status.NodeName,
				VendorID:     usbDev.Status.VendorID,
				ProductID:    usbDev.Status.ProductID,
				DevicePath:   usbDev.Status.DevicePath,
				PCIAddress:   usbDev.Status.PCIAddress,
				ResourceName: usbDev.Status.ResourceName,
				Description:  usbDev.Status.Description,
				ClassType:    usbDev.Status.ClassType,
				Enabled:      usbDev.Status.Enabled,
				Status:       usbDev.Status.Status,
				Message:      usbDev.Status.Message,
			}
		} else {
			node.USBDevice = &VMDeviceUSBInfo{Name: name, Missing: true}
		}
		if hasUSBClaim {
			node.USBDeviceClaim = &VMDeviceUSBClaimInfo{
				Name:       usbClaim.Metadata.Name,
				UserName:   usbClaim.Spec.UserName,
				NodeName:   usbClaim.Status.NodeName,
				PCIAddress: usbClaim.Status.PCIAddress,
			}
		} else {
			node.USBDeviceClaim = &VMDeviceUSBClaimInfo{Name: name, Missing: true}
		}
		return node
	}

	// 2. PCI / SR-IOV GPU (vGPU) / SR-IOV Network check
	pciDev, hasPCIDev := cache.pciDevices[name]
	pciClaim, hasPCIClaim := cache.pciClaims[name]
	vgpuDev, hasVGPU := cache.vgpus[name]

	// Also follow ownerReferences from PCIDeviceClaim if names ever differ
	if hasPCIClaim {
		for _, ref := range pciClaim.Metadata.OwnerReferences {
			if ref.Kind == "PCIDevice" && !hasPCIDev {
				if d, ok := cache.pciDevices[ref.Name]; ok {
					pciDev = d
					hasPCIDev = true
				}
			}
			if ref.Kind == "VGPUDevice" && !hasVGPU {
				if v, ok := cache.vgpus[ref.Name]; ok {
					vgpuDev = v
					hasVGPU = true
				}
			}
		}
	}

	// Determine parent SRIOVGPUDevice
	parentSRIOVGPUName := ""
	if hasVGPU {
		parentSRIOVGPUName = vgpuDev.Metadata.Labels[common.ParentSRIOVGPUDeviceLabel]
	}
	if parentSRIOVGPUName == "" && hasPCIDev {
		parentSRIOVGPUName = pciDev.Metadata.Labels[common.ParentSRIOVGPUDeviceLabel]
	}
	if parentSRIOVGPUName == "" && hasPCIClaim {
		parentSRIOVGPUName = pciClaim.Metadata.Labels[common.ParentSRIOVGPUDeviceLabel]
	}
	if parentSRIOVGPUName == "" {
		parentSRIOVGPUName = cache.vgpuToSRIOVGPU[name]
	}

	// Determine parent SRIOVNetworkDevice
	parentSRIOVNetName := ""
	if hasPCIDev {
		parentSRIOVNetName = pciDev.Metadata.Labels[common.ParentSRIOVNetworkDeviceLabel]
	}
	if parentSRIOVNetName == "" && hasPCIClaim {
		parentSRIOVNetName = pciClaim.Metadata.Labels[common.ParentSRIOVNetworkDeviceLabel]
	}
	if parentSRIOVNetName == "" {
		parentSRIOVNetName = cache.vfToSRIOVNet[name]
	}

	isVGPU := hasVGPU || parentSRIOVGPUName != ""
	if !isVGPU && hasPCIClaim {
		for _, ref := range pciClaim.Metadata.OwnerReferences {
			if ref.Kind == "VGPUDevice" {
				isVGPU = true
				break
			}
		}
	}

	if isVGPU {
		if specType == "gpu" && !hasPCIDev && !hasPCIClaim {
			node.Kind = "legacy-vgpu"
		} else {
			node.Kind = "sriov-vgpu"
		}
		if parentSRIOVGPUName != "" {
			if sg, ok := cache.sriovGPUs[parentSRIOVGPUName]; ok {
				node.SRIOVGPU = &VMDeviceSRIOVGPUInfo{
					Name:      sg.Metadata.Name,
					NodeName:  sg.Spec.NodeName,
					Address:   sg.Spec.Address,
					Enabled:   sg.Spec.Enabled,
					VFCount:   len(sg.Status.VFAddresses),
					VGPUCount: len(sg.Status.VGPUDevices),
				}
			} else {
				node.SRIOVGPU = &VMDeviceSRIOVGPUInfo{Name: parentSRIOVGPUName, Missing: true}
			}
		}
		if hasVGPU {
			node.VGPU = &VMDeviceVGPUInfo{
				Name:                   vgpuDev.Metadata.Name,
				NodeName:               vgpuDev.Spec.NodeName,
				Address:                vgpuDev.Spec.Address,
				ParentGPUDeviceAddress: vgpuDev.Spec.ParentGPUDeviceAddress,
				VGPUTypeName:           vgpuDev.Spec.VGPUTypeName,
				ConfiguredVGPUTypeName: vgpuDev.Status.ConfiguredVGPUTypeName,
				Enabled:                vgpuDev.Spec.Enabled,
				VGPUStatus:             vgpuDev.Status.VGPUStatus,
				UUID:                   vgpuDev.Status.UUID,
			}
		} else {
			node.VGPU = &VMDeviceVGPUInfo{Name: name, Missing: true}
		}
		if node.Kind == "sriov-vgpu" {
			attachPCIDeviceAndClaim(&node, name, pciDev, hasPCIDev, pciClaim, hasPCIClaim)
		}
		return node
	}

	if parentSRIOVNetName != "" {
		node.Kind = "sriov-network"
		if sn, ok := cache.sriovNetworks[parentSRIOVNetName]; ok {
			iface := sn.Metadata.Annotations[common.SRIOVInterfaceNameAnnotationKey]
			if iface == "" {
				iface = sn.Metadata.Annotations[common.SRIOVInterfaceNameAnnotationKeyFixed]
			}
			node.SRIOVNetwork = &VMDeviceSRIOVNetworkInfo{
				Name:          sn.Metadata.Name,
				NodeName:      sn.Spec.NodeName,
				Address:       sn.Spec.Address,
				InterfaceName: iface,
				NumVFs:        sn.Spec.NumVFs,
				VFCount:       len(sn.Status.VFPCIDevices),
				Status:        sn.Status.Status,
			}
		} else {
			node.SRIOVNetwork = &VMDeviceSRIOVNetworkInfo{Name: parentSRIOVNetName, Missing: true}
		}
		attachPCIDeviceAndClaim(&node, name, pciDev, hasPCIDev, pciClaim, hasPCIClaim)
		return node
	}

	if hasPCIDev || hasPCIClaim {
		node.Kind = "pci"
		attachPCIDeviceAndClaim(&node, name, pciDev, hasPCIDev, pciClaim, hasPCIClaim)
		return node
	}

	return node
}

func attachPCIDeviceAndClaim(
	node *VMDeviceChainNode,
	name string,
	pciDev common.PCIDeviceResource, hasPCIDev bool,
	pciClaim common.PCIDeviceClaimResource, hasPCIClaim bool,
) {
	if hasPCIDev {
		node.PCIDevice = &VMDevicePCIInfo{
			Name:                 pciDev.Metadata.Name,
			NodeName:             pciDev.Status.NodeName,
			Address:              pciDev.Status.Address,
			VendorID:             pciDev.Status.VendorID,
			DeviceID:             pciDev.Status.DeviceID,
			ClassID:              pciDev.Status.ClassID,
			IOMMUGroup:           pciDev.Status.IOMMUGroup,
			ResourceName:         pciDev.Status.ResourceName,
			OverrideResourceName: pciDev.Metadata.Annotations[common.PCIDeviceOverrideResourceNameAnnKey],
			KernelDriverInUse:    pciDev.Status.KernelDriverInUse,
			Description:          pciDev.Status.Description,
		}
	} else {
		node.PCIDevice = &VMDevicePCIInfo{Name: name, Missing: true}
	}

	if hasPCIClaim {
		ownerKinds := make([]string, 0, len(pciClaim.Metadata.OwnerReferences))
		for _, ref := range pciClaim.Metadata.OwnerReferences {
			if ref.Kind != "" {
				ownerKinds = append(ownerKinds, ref.Kind)
			}
		}
		node.PCIDeviceClaim = &VMDevicePCIClaimInfo{
			Name:                   pciClaim.Metadata.Name,
			NodeName:               pciClaim.Spec.NodeName,
			Address:                pciClaim.Spec.Address,
			UserName:               pciClaim.Spec.UserName,
			DisableResourcePooling: pciClaim.Spec.DisableResourcePooling,
			SkipVFIOBinding:        pciClaim.Metadata.Annotations[common.SkipVFIOBindingAnnotationKey] == "true",
			OverrideResourceName:   pciClaim.Metadata.Annotations[common.PCIDeviceOverrideResourceNameAnnKey],
			KernelDriverToUnbind:   pciClaim.Status.KernelDriverToUnbind,
			PassthroughEnabled:     pciClaim.Status.PassthroughEnabled,
			OwnerKinds:             ownerKinds,
		}
	} else {
		node.PCIDeviceClaim = &VMDevicePCIClaimInfo{Name: name, Missing: true}
	}
}

func checkDeviceChainFindings(
	node *VMDeviceChainNode,
	role string, // "spec" or "allocated"
	data *VMInspectorData,
	addFinding func(common.Finding),
) {
	if node == nil {
		return
	}

	if node.SRIOVGPU != nil {
		if node.SRIOVGPU.Missing {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "sriovgpudevice/" + node.SRIOVGPU.Name,
				Title:      fmt.Sprintf("Parent SRIOVGPUDevice %s not found", node.SRIOVGPU.Name),
				Message:    fmt.Sprintf("Referenced by %s device %q on VM %s/%s.", role, node.Name, data.VM.Namespace, data.VM.Name),
				Suggestion: "Verify the SR-IOV GPU hardware and pcidevices-controller status on the node.",
			})
		} else if !node.SRIOVGPU.Enabled {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "sriovgpudevice/" + node.SRIOVGPU.Name,
				Title:      fmt.Sprintf("Parent SRIOVGPUDevice %s is disabled", node.SRIOVGPU.Name),
				Message:    fmt.Sprintf("SRIOVGPUDevice %s (address %s on %s) has spec.enabled=false.", node.SRIOVGPU.Name, node.SRIOVGPU.Address, node.SRIOVGPU.NodeName),
				Suggestion: "Enable SRIOVGPUDevice before using its vGPU virtual functions.",
			})
		}
	}

	if node.SRIOVNetwork != nil {
		if node.SRIOVNetwork.Missing {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "sriovnetworkdevice/" + node.SRIOVNetwork.Name,
				Title:      fmt.Sprintf("Parent SRIOVNetworkDevice %s not found", node.SRIOVNetwork.Name),
				Message:    fmt.Sprintf("Referenced by %s device %q on VM %s/%s.", role, node.Name, data.VM.Namespace, data.VM.Name),
				Suggestion: "Verify SR-IOV NIC discovery and pcidevices-controller status on the node.",
			})
		} else if node.SRIOVNetwork.NumVFs <= 0 || (node.SRIOVNetwork.Status != "" && node.SRIOVNetwork.Status != common.SRIOVNetworkDeviceEnabled) {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "sriovnetworkdevice/" + node.SRIOVNetwork.Name,
				Title:      fmt.Sprintf("Parent SRIOVNetworkDevice %s is disabled or has 0 VFs", node.SRIOVNetwork.Name),
				Message:    fmt.Sprintf("SRIOVNetworkDevice %s has numVFs=%d, status=%q.", node.SRIOVNetwork.Name, node.SRIOVNetwork.NumVFs, node.SRIOVNetwork.Status),
				Suggestion: "Configure spec.numVFs > 0 on the SRIOVNetworkDevice to expose VF PCI devices.",
			})
		}
	}

	if node.VGPU != nil {
		if node.VGPU.Missing {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "vgpudevice/" + node.VGPU.Name,
				Title:      fmt.Sprintf("VGPUDevice %s not found", node.VGPU.Name),
				Message:    fmt.Sprintf("Referenced by %s device %q on VM %s/%s.", role, node.Name, data.VM.Namespace, data.VM.Name),
				Suggestion: "Check vGPU configuration and pcidevices-controller logs on the host node.",
			})
		} else if !node.VGPU.Enabled || node.VGPU.VGPUStatus != common.VGPUStatusEnabled {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "vgpudevice/" + node.VGPU.Name,
				Title:      fmt.Sprintf("VGPUDevice %s is not configured", node.VGPU.Name),
				Message:    fmt.Sprintf("VGPUDevice %s has spec.enabled=%v, status.vGPUStatus=%q.", node.VGPU.Name, node.VGPU.Enabled, node.VGPU.VGPUStatus),
				Suggestion: "Ensure the vGPU profile is enabled and configured on the node.",
			})
		}
	}

	if node.PCIDevice != nil && node.PCIDevice.Missing {
		addFinding(common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "device",
			Resource:   "pcidevice/" + node.PCIDevice.Name,
			Title:      fmt.Sprintf("PCIDevice %s not found", node.PCIDevice.Name),
			Message:    fmt.Sprintf("Referenced by %s device %q on VM %s/%s.", role, node.Name, data.VM.Namespace, data.VM.Name),
			Suggestion: "Check whether the PCI device is still present on the node and reconciled by pcidevices-controller.",
		})
	}

	if node.PCIDeviceClaim != nil {
		if node.PCIDeviceClaim.Missing {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "pcideviceclaim/" + node.PCIDeviceClaim.Name,
				Title:      fmt.Sprintf("PCIDeviceClaim %s not found", node.PCIDeviceClaim.Name),
				Message:    fmt.Sprintf("VM %s/%s references %s device %q, but no matching PCIDeviceClaim exists.", data.VM.Namespace, data.VM.Name, role, node.Name),
				Suggestion: "Create or enable the PCIDeviceClaim (or VGPUDevice) so the device is bound for passthrough.",
			})
		} else if !node.PCIDeviceClaim.PassthroughEnabled {
			addFinding(common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "device",
				Resource:   "pcideviceclaim/" + node.PCIDeviceClaim.Name,
				Title:      fmt.Sprintf("PCIDeviceClaim %s passthrough is not enabled", node.PCIDeviceClaim.Name),
				Message:    fmt.Sprintf("PCIDeviceClaim %s reports status.passthroughEnabled=false.", node.PCIDeviceClaim.Name),
				Suggestion: "Check pcidevices-controller logs on the node for VFIO binding or IOMMU errors.",
			})
		}
	}

	if node.USBDevice != nil {
		if node.USBDevice.Missing {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "usbdevice/" + node.USBDevice.Name,
				Title:      fmt.Sprintf("USBDevice %s not found", node.USBDevice.Name),
				Message:    fmt.Sprintf("Referenced by %s device %q on VM %s/%s.", role, node.Name, data.VM.Namespace, data.VM.Name),
				Suggestion: "Verify the USB device is attached to the node.",
			})
		} else if node.USBDevice.Status == common.USBDeviceStatusOrphaned {
			addFinding(common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "device",
				Resource:   "usbdevice/" + node.USBDevice.Name,
				Title:      fmt.Sprintf("USBDevice %s is orphaned", node.USBDevice.Name),
				Message:    common.DefaultString(node.USBDevice.Message, fmt.Sprintf("USBDevice %s on node %s is in orphaned state.", node.USBDevice.Name, node.USBDevice.NodeName)),
				Suggestion: "The USB device may have been unplugged or its devicePath changed; re-claim the active USBDevice.",
			})
		} else if !node.USBDevice.Enabled {
			addFinding(common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "device",
				Resource:   "usbdevice/" + node.USBDevice.Name,
				Title:      fmt.Sprintf("USBDevice %s is disabled", node.USBDevice.Name),
				Message:    fmt.Sprintf("USBDevice %s has status.enabled=false.", node.USBDevice.Name),
				Suggestion: "Verify the USBDeviceClaim and USB device plugin on the node.",
			})
		}
	}

	if node.USBDeviceClaim != nil && node.USBDeviceClaim.Missing {
		addFinding(common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "device",
			Resource:   "usbdeviceclaim/" + node.USBDeviceClaim.Name,
			Title:      fmt.Sprintf("USBDeviceClaim %s not found", node.USBDeviceClaim.Name),
			Message:    fmt.Sprintf("Referenced by %s device %q on VM %s/%s.", role, node.Name, data.VM.Namespace, data.VM.Name),
			Suggestion: "Ensure a USBDeviceClaim exists for this USBDevice.",
		})
	}
}

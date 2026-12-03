package vm

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	corev1 "k8s.io/api/core/v1"
)

func RunVMInspector(exec executor.Executor, version model.Version, workspaceName, namespace, vmName string) (*common.DiagnosticReport, error) {
	if err := utils.ValidateK8sName("namespace", namespace); err != nil {
		return nil, err
	}
	if err := utils.ValidateK8sName("vmName", vmName); err != nil {
		return nil, err
	}

	report := common.NewReport("vm", workspaceName, version)

	data := &VMInspectorData{
		VM:         VMSummaryInfo{Name: vmName, Namespace: namespace, Conditions: []VMCondition{}},
		VMI:        VMISummaryInfo{Interfaces: []VMIInterfaceInfo{}, Conditions: []VMCondition{}},
		Pods:       []VMPodInfo{},
		Migrations: []VMMigrationInfo{},
		Volumes:    []VMVolumeChain{},
		Networks:   []VMNetworkInfo{},
		Events:     []VMEventInfo{},
	}

	var (
		vmRes         common.KubectlResult
		vmiRes        common.KubectlResult
		kvConfigRes   common.KubectlResult
		podsHarvRes   common.KubectlResult
		podsKVRes     common.KubectlResult
		migrationsRes common.KubectlResult
		pvcsRes       common.KubectlResult
		scsRes        common.KubectlResult
		vmImagesRes   common.KubectlResult
		lhVolsRes     common.KubectlResult
		lhReplicasRes common.KubectlResult
		nadsRes       common.KubectlResult
		eventsRes     common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&vmRes, "get", "virtualmachine.kubevirt.io", vmName, "-n", namespace, "-o", "json")
	batch.Run(&vmiRes, "get", "virtualmachineinstance.kubevirt.io", vmName, "-n", namespace, "-o", "json")
	batch.Run(&kvConfigRes, "get", "kubevirt.kubevirt.io", "kubevirt", "-n", "harvester-system", "-o", "json")
	batch.Run(&podsHarvRes, "get", "pods", "-n", namespace, "-l", fmt.Sprintf("harvesterhci.io/vmName=%s", vmName), "-o", "json")
	batch.Run(&podsKVRes, "get", "pods", "-n", namespace, "-l", fmt.Sprintf("vm.kubevirt.io/name=%s", vmName), "-o", "json")
	batch.Run(&migrationsRes, "get", "virtualmachineinstancemigrations.kubevirt.io", "-n", namespace, "-o", "json")
	batch.Run(&pvcsRes, "get", "pvc", "-n", namespace, "-o", "json")
	batch.Run(&scsRes, "get", "storageclass", "-o", "json")
	batch.Run(&vmImagesRes, "get", "virtualmachineimages.harvesterhci.io", "-A", "-o", "json")
	batch.Run(&lhVolsRes, "get", "volumes.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&lhReplicasRes, "get", "replicas.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&nadsRes, "get", "network-attachment-definitions.k8s.cni.cncf.io", "-A", "-o", "json")
	batch.Run(&eventsRes, "get", "events", "-n", namespace, "-o", "json")
	batch.Wait()

	if vmRes.Err != nil || strings.TrimSpace(vmRes.Stdout) == "" {
		return nil, fmt.Errorf("VirtualMachine %s/%s not found: %s", namespace, vmName, common.FormatKubectlErr(vmRes.Err, vmRes.Stderr))
	}

	// 1. Parse VM spec & status (also extracts volume specs, network specs & host device specs)
	volSpecs, netSpecs, devSpecs, err := parseVMResource(vmRes.Stdout, data, report)
	if err != nil {
		return nil, fmt.Errorf("failed to parse VirtualMachine %s/%s: %w", namespace, vmName, err)
	}

	// 1b. Parse KubeVirt cluster config (optional)
	if kvConfigRes.Err == nil && strings.TrimSpace(kvConfigRes.Stdout) != "" {
		data.KubeVirtConfig = common.ParseKubeVirtConfig(kvConfigRes.Stdout)
	}

	// 2. Parse VMI (optional — absent when VM is stopped)
	if vmiRes.Err == nil && strings.TrimSpace(vmiRes.Stdout) != "" {
		if err := parseVMIResource(vmiRes.Stdout, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("vmi: %v", err))
		}
	} else if common.IsNotFoundErr(vmiRes.Stderr, vmiRes.Err) || common.IsMissingResourceErr(vmiRes.Stderr, vmiRes.Err) {
		// Confirmed absent: check if VM expects to be running while VMI does not exist.
		expectedRunning := isVMExpectedRunning(data.VM)
		if expectedRunning && !strings.EqualFold(data.VM.PrintableStatus, "Stopped") && !strings.EqualFold(data.VM.PrintableStatus, "Halted") {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "vm",
				Resource:   fmt.Sprintf("vm/%s/%s", namespace, vmName),
				Title:      "VirtualMachineInstance is missing for a non-stopped VM",
				Message:    fmt.Sprintf("VM printableStatus is %q, but no VirtualMachineInstance exists.", data.VM.PrintableStatus),
				Suggestion: "Check VM conditions and namespace events below for scheduling, volume, or virt-controller errors.",
			})
		}
	} else if vmiRes.Err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("vmi: %s", common.FormatKubectlErr(vmiRes.Err, vmiRes.Stderr)))
	}

	// 3. Parse virt-launcher Pods (merge harvesterhci.io/vmName and vm.kubevirt.io/name selectors)
	podNames := map[string]struct{}{}
	pendingSpecs := map[string]corev1.PodSpec{}
	if podsHarvRes.Err != nil && strings.TrimSpace(podsHarvRes.Stdout) == "" &&
		podsKVRes.Err != nil && strings.TrimSpace(podsKVRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %s", common.FormatKubectlErr(podsHarvRes.Err, podsHarvRes.Stderr)))
	} else if err := parseVMPods(podsHarvRes.Stdout, podsKVRes.Stdout, data, report, podNames, pendingSpecs); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %v", err))
	}

	// 3b. Explain unscheduled Pending pods (one extra kubectl call, only when such pods exist)
	if len(pendingSpecs) > 0 {
		if err := analyzePendingPodScheduling(exec, pendingSpecs, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("scheduling: %v", err))
		}
	}

	// 4. Parse Migrations
	migrationNames := map[string]struct{}{}
	if migrationsRes.Err != nil && strings.TrimSpace(migrationsRes.Stdout) == "" {
		if !common.IsMissingResourceErr(migrationsRes.Stderr, migrationsRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("migrations: %s", common.FormatKubectlErr(migrationsRes.Err, migrationsRes.Stderr)))
		}
	} else if err := parseVMMigrations(migrationsRes.Stdout, vmName, data, report, migrationNames); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("migrations: %v", err))
	}

	// 5. Link Storage Chain: VM volumes -> PVC -> SC/VMImage -> PV -> Longhorn Volume -> Replicas
	pvcNames := map[string]struct{}{}
	linkVMStorage(volSpecs, namespace, pvcsRes, scsRes, vmImagesRes, lhVolsRes, lhReplicasRes, data, report, pvcNames)

	// 6. Link Networks: VM networks -> NAD + VMI interfaces
	linkVMNetworks(netSpecs, namespace, nadsRes, data, report)

	// 6b. Link Host Devices / GPUs (conditional — zero extra kubectl calls for VMs without passthrough devices)
	kvRaw := ""
	if kvConfigRes.Err == nil {
		kvRaw = kvConfigRes.Stdout
	}
	linkVMHostDevices(exec, devSpecs, kvRaw, data, report)

	// 7. Filter relevant Events
	if eventsRes.Err != nil && strings.TrimSpace(eventsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("events: %s", common.FormatKubectlErr(eventsRes.Err, eventsRes.Stderr)))
	} else if strings.TrimSpace(eventsRes.Stdout) != "" {
		if err := parseVMEvents(eventsRes.Stdout, vmName, podNames, pvcNames, migrationNames, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("events: %v", err))
		}
	}

	common.FinalizeReport(report, data, buildVMSummaryText(data, common.CountFindings(report.Findings)))
	return report, nil
}

func buildVMSummaryText(data *VMInspectorData, counts common.FindingCounts) string {
	node := "unscheduled"
	if data.VMI.Exists && data.VMI.NodeName != "" {
		node = data.VMI.NodeName
	}
	devicePart := ""
	if len(data.HostDevices) > 0 {
		devicePart = fmt.Sprintf(", %d host devices", len(data.HostDevices))
	}
	return fmt.Sprintf(
		"VM %s/%s is %s (ready=%v, node=%s): %d pods, %d migrations, %d volumes, %d networks%s, %d events (%d critical, %d warning findings).",
		data.VM.Namespace, data.VM.Name, data.VM.PrintableStatus, data.VM.Ready, node,
		len(data.Pods), len(data.Migrations), len(data.Volumes), len(data.Networks), devicePart, len(data.Events),
		counts.Critical, counts.Warning,
	)
}

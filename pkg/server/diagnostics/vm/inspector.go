package vm

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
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

	// 1. Parse VM spec & status (also extracts volume specs & network specs)
	volSpecs, netSpecs, err := parseVMResource(vmRes.Stdout, data, report)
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
	if podsHarvRes.Err != nil && strings.TrimSpace(podsHarvRes.Stdout) == "" &&
		podsKVRes.Err != nil && strings.TrimSpace(podsKVRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %s", common.FormatKubectlErr(podsHarvRes.Err, podsHarvRes.Stderr)))
	} else if err := parseVMPods(podsHarvRes.Stdout, podsKVRes.Stdout, data, report, podNames); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %v", err))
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

type rawVMNetworkSpec struct {
	Name   string `json:"name"`
	Pod    any    `json:"pod"`
	Multus *struct {
		NetworkName string `json:"networkName"`
	} `json:"multus"`
}

func parseVMResource(raw string, data *VMInspectorData, report *common.DiagnosticReport) ([]common.RawVMVolumeSpec, []rawVMNetworkSpec, error) {
	var vm struct {
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Spec struct {
			RunStrategy string `json:"runStrategy"`
			Running     *bool  `json:"running"`
			Template    struct {
				Spec struct {
					EvictionStrategy string            `json:"evictionStrategy"`
					NodeSelector     map[string]string `json:"nodeSelector"`
					Domain           struct {
						CPU struct {
							Cores   int `json:"cores"`
							Sockets int `json:"sockets"`
							Threads int `json:"threads"`
						} `json:"cpu"`
						Memory struct {
							Guest string `json:"guest"`
						} `json:"memory"`
						Resources struct {
							Limits struct {
								Memory string `json:"memory"`
							} `json:"limits"`
							Requests struct {
								Memory string `json:"memory"`
							} `json:"requests"`
						} `json:"resources"`
					} `json:"domain"`
					Volumes  []common.RawVMVolumeSpec `json:"volumes"`
					Networks []rawVMNetworkSpec       `json:"networks"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
		Status struct {
			PrintableStatus string        `json:"printableStatus"`
			Ready           bool          `json:"ready"`
			Conditions      []VMCondition `json:"conditions"`
		} `json:"status"`
	}

	if err := json.Unmarshal([]byte(raw), &vm); err != nil {
		return nil, nil, err
	}

	cores := vm.Spec.Template.Spec.Domain.CPU.Cores
	if vm.Spec.Template.Spec.Domain.CPU.Sockets > 1 && cores > 0 {
		cores *= vm.Spec.Template.Spec.Domain.CPU.Sockets
	}
	mem := vm.Spec.Template.Spec.Domain.Memory.Guest
	if mem == "" {
		mem = vm.Spec.Template.Spec.Domain.Resources.Limits.Memory
	}
	if mem == "" {
		mem = vm.Spec.Template.Spec.Domain.Resources.Requests.Memory
	}

	data.VM = VMSummaryInfo{
		Name:             vm.Metadata.Name,
		Namespace:        vm.Metadata.Namespace,
		RunStrategy:      vm.Spec.RunStrategy,
		Running:          vm.Spec.Running,
		EvictionStrategy: vm.Spec.Template.Spec.EvictionStrategy,
		PrintableStatus:  common.DefaultString(vm.Status.PrintableStatus, "Unknown"),
		Ready:            vm.Status.Ready,
		CPUCores:         cores,
		Memory:           mem,
		NodeSelector:     vm.Spec.Template.Spec.NodeSelector,
		Conditions:       vm.Status.Conditions,
	}
	if data.VM.Conditions == nil {
		data.VM.Conditions = []VMCondition{}
	}

	ps := data.VM.PrintableStatus
	if ps != "Running" && ps != "Stopped" && ps != "Halted" {
		sev := common.SeverityWarning
		if strings.Contains(strings.ToLower(ps), "error") || strings.Contains(strings.ToLower(ps), "crash") {
			sev = common.SeverityCritical
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   sev,
			Category:   "vm",
			Resource:   fmt.Sprintf("vm/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      fmt.Sprintf("VM is in %s state", ps),
			Message:    common.DefaultString(findVMConditionMessage(data.VM.Conditions), fmt.Sprintf("VirtualMachine printableStatus is %s (ready=%v)", ps, data.VM.Ready)),
			Suggestion: "Inspect VM conditions, virt-launcher pod status, and storage volumes below.",
		})
	} else if ps == "Running" && !data.VM.Ready {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "vm",
			Resource:   fmt.Sprintf("vm/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      "VM reports Running but Ready=False",
			Message:    common.DefaultString(findVMConditionMessage(data.VM.Conditions), "VM Ready condition is False"),
			Suggestion: "Check VMI conditions and virt-launcher pod readiness.",
		})
	}

	return vm.Spec.Template.Spec.Volumes, vm.Spec.Template.Spec.Networks, nil
}

func isVMExpectedRunning(vm VMSummaryInfo) bool {
	if vm.Running != nil {
		return *vm.Running
	}
	switch strings.ToLower(vm.RunStrategy) {
	case "halted", "manual":
		return false
	default:
		return true
	}
}

func findVMConditionMessage(conds []VMCondition) string {
	for _, c := range conds {
		if c.Status == "False" && (c.Message != "" || c.Reason != "") {
			return fmt.Sprintf("%s: %s", c.Type, common.DefaultString(c.Message, c.Reason))
		}
	}
	return ""
}

func parseVMIResource(raw string, data *VMInspectorData, report *common.DiagnosticReport) error {
	var vmi struct {
		Status struct {
			Phase       string `json:"phase"`
			NodeName    string `json:"nodeName"`
			GuestOSInfo struct {
				PrettyName string `json:"prettyName"`
				Name       string `json:"name"`
			} `json:"guestOSInfo"`
			Interfaces     []VMIInterfaceInfo     `json:"interfaces"`
			MigrationState *VMIMigrationStateInfo `json:"migrationState"`
			Conditions     []VMCondition          `json:"conditions"`
		} `json:"status"`
	}

	if err := json.Unmarshal([]byte(raw), &vmi); err != nil {
		return err
	}

	guestOS := vmi.Status.GuestOSInfo.PrettyName
	if guestOS == "" {
		guestOS = vmi.Status.GuestOSInfo.Name
	}

	data.VMI = VMISummaryInfo{
		Exists:         true,
		Phase:          vmi.Status.Phase,
		NodeName:       vmi.Status.NodeName,
		GuestOS:        guestOS,
		Interfaces:     vmi.Status.Interfaces,
		MigrationState: vmi.Status.MigrationState,
		Conditions:     vmi.Status.Conditions,
	}
	if data.VMI.Interfaces == nil {
		data.VMI.Interfaces = []VMIInterfaceInfo{}
	}
	if data.VMI.Conditions == nil {
		data.VMI.Conditions = []VMCondition{}
	}

	if vmi.Status.Phase != "" && vmi.Status.Phase != "Running" {
		sev := common.SeverityWarning
		if vmi.Status.Phase == "Failed" {
			sev = common.SeverityCritical
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   sev,
			Category:   "vmi",
			Resource:   fmt.Sprintf("vmi/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      fmt.Sprintf("VMI phase is %s", vmi.Status.Phase),
			Message:    common.DefaultString(findVMConditionMessage(data.VMI.Conditions), fmt.Sprintf("VMI on node %q is in phase %s", vmi.Status.NodeName, vmi.Status.Phase)),
			Suggestion: fmt.Sprintf("Check virt-handler and virt-launcher logs on node %s.", common.DefaultString(vmi.Status.NodeName, "<unscheduled>")),
		})
	}

	if vmi.Status.MigrationState != nil && vmi.Status.MigrationState.Failed {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "migration",
			Resource:   fmt.Sprintf("vmi/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      "Latest VMI live migration failed",
			Message:    fmt.Sprintf("Migration from %s to %s failed.", vmi.Status.MigrationState.SourceNode, vmi.Status.MigrationState.TargetNode),
			Suggestion: "Switch to the Live Migration tab to check nodeSelector/node label compatibility, or inspect VMIM details below.",
		})
	}

	return nil
}

func parseVMPods(harvRaw, kvRaw string, data *VMInspectorData, report *common.DiagnosticReport, podNames map[string]struct{}) error {
	type podList struct {
		Items []struct {
			Metadata struct {
				Name              string `json:"name"`
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			Spec struct {
				NodeName string `json:"nodeName"`
			} `json:"spec"`
			Status struct {
				Phase             string `json:"phase"`
				Reason            string `json:"reason"`
				PodIP             string `json:"podIP"`
				ContainerStatuses []struct {
					Ready        bool `json:"ready"`
					RestartCount int  `json:"restartCount"`
					State        struct {
						Waiting *struct {
							Reason string `json:"reason"`
						} `json:"waiting"`
						Terminated *struct {
							Reason   string `json:"reason"`
							ExitCode int    `json:"exitCode"`
						} `json:"terminated"`
					} `json:"state"`
				} `json:"containerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}

	for _, raw := range []string{harvRaw, kvRaw} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var list podList
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			continue
		}
		for _, item := range list.Items {
			if _, seen := podNames[item.Metadata.Name]; seen {
				continue
			}
			podNames[item.Metadata.Name] = struct{}{}

			total := len(item.Status.ContainerStatuses)
			ready := 0
			restarts := 0
			reason := item.Status.Reason
			isCritical := false
			for _, cs := range item.Status.ContainerStatuses {
				if cs.Ready {
					ready++
				}
				restarts += cs.RestartCount
				if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
					if reason == "" {
						reason = cs.State.Waiting.Reason
					}
					if common.IsCriticalPodReason(cs.State.Waiting.Reason) {
						isCritical = true
					}
				}
				if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
					if reason == "" {
						reason = common.DefaultString(cs.State.Terminated.Reason, fmt.Sprintf("ExitCode:%d", cs.State.Terminated.ExitCode))
					}
					isCritical = true
				}
			}

			p := VMPodInfo{
				Name:              item.Metadata.Name,
				Phase:             item.Status.Phase,
				ReadyCount:        fmt.Sprintf("%d/%d", ready, total),
				Reason:            reason,
				Restarts:          restarts,
				NodeName:          item.Spec.NodeName,
				PodIP:             item.Status.PodIP,
				CreationTimestamp: item.Metadata.CreationTimestamp,
			}
			data.Pods = append(data.Pods, p)

			if p.Phase == "Failed" || p.Phase == "Pending" || isCritical || (p.Phase == "Running" && total > 0 && ready < total) {
				sev := common.SeverityWarning
				if p.Phase == "Failed" || isCritical {
					sev = common.SeverityCritical
				}
				report.Findings = append(report.Findings, common.Finding{
					Severity:   sev,
					Category:   "pod",
					Resource:   fmt.Sprintf("pod/%s/%s", data.VM.Namespace, p.Name),
					Title:      fmt.Sprintf("virt-launcher pod is %s (%s)", p.Phase, common.DefaultString(p.Reason, p.ReadyCount)),
					Message:    fmt.Sprintf("Pod %s on node %s has ready=%s, restarts=%d.", p.Name, common.DefaultString(p.NodeName, "<unscheduled>"), p.ReadyCount, p.Restarts),
					Suggestion: fmt.Sprintf("Check logs/%s/%s.log in the extracted bundle or run kubectl describe pod.", data.VM.Namespace, p.Name),
				})
			}
		}
	}

	sort.Slice(data.Pods, func(i, j int) bool {
		return data.Pods[i].CreationTimestamp > data.Pods[j].CreationTimestamp
	})

	return nil
}

func parseVMMigrations(raw, vmName string, data *VMInspectorData, report *common.DiagnosticReport, migrationNames map[string]struct{}) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name              string `json:"name"`
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			Spec struct {
				VMIName string `json:"vmiName"`
			} `json:"spec"`
			Status struct {
				Phase          string `json:"phase"`
				MigrationState struct {
					SourceNode    string `json:"sourceNode"`
					TargetNode    string `json:"targetNode"`
					SourcePod     string `json:"sourcePod"`
					TargetPod     string `json:"targetPod"`
					Completed     bool   `json:"completed"`
					Failed        bool   `json:"failed"`
					FailureReason string `json:"failureReason"`
				} `json:"migrationState"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	for _, item := range list.Items {
		if item.Spec.VMIName != vmName {
			continue
		}
		migrationNames[item.Metadata.Name] = struct{}{}
		m := VMMigrationInfo{
			Name:              item.Metadata.Name,
			Phase:             item.Status.Phase,
			CreationTimestamp: item.Metadata.CreationTimestamp,
			SourceNode:        item.Status.MigrationState.SourceNode,
			TargetNode:        item.Status.MigrationState.TargetNode,
			SourcePod:         item.Status.MigrationState.SourcePod,
			TargetPod:         item.Status.MigrationState.TargetPod,
			Completed:         item.Status.MigrationState.Completed,
			Failed:            item.Status.MigrationState.Failed || strings.EqualFold(item.Status.Phase, "Failed"),
			FailureReason:     item.Status.MigrationState.FailureReason,
		}
		data.Migrations = append(data.Migrations, m)
	}

	sort.Slice(data.Migrations, func(i, j int) bool {
		return data.Migrations[i].CreationTimestamp > data.Migrations[j].CreationTimestamp
	})

	failedCount := 0
	for _, m := range data.Migrations {
		if m.Failed {
			failedCount++
		}
	}
	if failedCount > 0 {
		latest := data.Migrations[0]
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "migration",
			Resource:   fmt.Sprintf("vmim/%s/%s", data.VM.Namespace, latest.Name),
			Title:      fmt.Sprintf("%d of %d VM migrations failed", failedCount, len(data.Migrations)),
			Message:    common.DefaultString(latest.FailureReason, fmt.Sprintf("Latest migration %s phase=%s (%s -> %s)", latest.Name, latest.Phase, latest.SourceNode, latest.TargetNode)),
			Suggestion: "Use the Live Migration tab to verify nodeSelector/node label compatibility across nodes.",
		})
	}

	return nil
}

func parseVMEvents(
	raw string,
	vmName string,
	podNames map[string]struct{},
	pvcNames map[string]struct{},
	migrationNames map[string]struct{},
	data *VMInspectorData,
	report *common.DiagnosticReport,
) error {
	var list struct {
		Items []struct {
			Type     string `json:"type"`
			Reason   string `json:"reason"`
			Message  string `json:"message"`
			Count    int    `json:"count"`
			Metadata struct {
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			LastTimestamp  string `json:"lastTimestamp"`
			EventTime      string `json:"eventTime"`
			InvolvedObject struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"involvedObject"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	matched := []VMEventInfo{}
	warningCount := 0
	for _, item := range list.Items {
		objName := item.InvolvedObject.Name
		relevant := objName == vmName
		if !relevant {
			_, relevant = podNames[objName]
		}
		if !relevant {
			_, relevant = pvcNames[objName]
		}
		if !relevant {
			_, relevant = migrationNames[objName]
		}
		if !relevant {
			continue
		}

		ts := item.LastTimestamp
		if ts == "" {
			ts = item.EventTime
		}
		if ts == "" {
			ts = item.Metadata.CreationTimestamp
		}
		cnt := item.Count
		if cnt == 0 {
			cnt = 1
		}
		if strings.EqualFold(item.Type, "Warning") {
			warningCount++
		}
		matched = append(matched, VMEventInfo{
			Type:          item.Type,
			Reason:        item.Reason,
			InvolvedKind:  item.InvolvedObject.Kind,
			InvolvedName:  objName,
			Message:       strings.TrimSpace(item.Message),
			Count:         cnt,
			LastTimestamp: ts,
		})
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].LastTimestamp > matched[j].LastTimestamp
	})

	if len(matched) > maxVMEvents {
		data.Events = matched[:maxVMEvents]
	} else {
		data.Events = matched
	}

	if warningCount > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityInfo,
			Category:   "event",
			Resource:   fmt.Sprintf("vm/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      fmt.Sprintf("%d Warning events associated with this VM", warningCount),
			Message:    "Review the VM Events table for scheduling, volume attachment, or migration warnings.",
			Suggestion: "Correlate event timestamps with virt-launcher and virt-handler logs.",
		})
	}

	return nil
}

func buildVMSummaryText(data *VMInspectorData, counts common.FindingCounts) string {
	node := "unscheduled"
	if data.VMI.Exists && data.VMI.NodeName != "" {
		node = data.VMI.NodeName
	}
	return fmt.Sprintf(
		"VM %s/%s is %s (ready=%v, node=%s): %d pods, %d migrations, %d volumes, %d networks, %d events (%d critical, %d warning findings).",
		data.VM.Namespace, data.VM.Name, data.VM.PrintableStatus, data.VM.Ready, node,
		len(data.Pods), len(data.Migrations), len(data.Volumes), len(data.Networks), len(data.Events),
		counts.Critical, counts.Warning,
	)
}

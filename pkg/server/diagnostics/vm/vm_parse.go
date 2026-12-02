package vm

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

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

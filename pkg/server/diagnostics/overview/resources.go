package overview

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeLonghornVolumes(raw string, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Size   string `json:"size"`
				NodeID string `json:"nodeID"`
			} `json:"spec"`
			Status struct {
				State            string `json:"state"`
				Robustness       string `json:"robustness"`
				CurrentNodeID    string `json:"currentNodeID"`
				KubernetesStatus struct {
					Namespace string `json:"namespace"`
					PVCName   string `json:"pvcName"`
				} `json:"kubernetesStatus"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.VolumesTotal = len(list.Items)

	for _, item := range list.Items {
		state := strings.ToLower(item.Status.State)
		robustness := strings.ToLower(item.Status.Robustness)
		nodeID := item.Status.CurrentNodeID
		if nodeID == "" {
			nodeID = item.Spec.NodeID
		}

		switch {
		case robustness == "faulted":
			data.Summary.VolumesFaulted++
			data.UnhealthyVolumes = append(data.UnhealthyVolumes, UnhealthyVolume{
				Name:         item.Metadata.Name,
				State:        item.Status.State,
				Robustness:   item.Status.Robustness,
				NodeID:       nodeID,
				PVCName:      item.Status.KubernetesStatus.PVCName,
				PVCNamespace: item.Status.KubernetesStatus.Namespace,
				Size:         item.Spec.Size,
			})
		case robustness == "degraded":
			data.Summary.VolumesDegraded++
			data.UnhealthyVolumes = append(data.UnhealthyVolumes, UnhealthyVolume{
				Name:         item.Metadata.Name,
				State:        item.Status.State,
				Robustness:   item.Status.Robustness,
				NodeID:       nodeID,
				PVCName:      item.Status.KubernetesStatus.PVCName,
				PVCNamespace: item.Status.KubernetesStatus.Namespace,
				Size:         item.Spec.Size,
			})
		case state == "detached":
			data.Summary.VolumesDetached++
		case robustness == "healthy":
			data.Summary.VolumesHealthy++
		}
	}

	sort.Slice(data.UnhealthyVolumes, func(i, j int) bool {
		return data.UnhealthyVolumes[i].Name < data.UnhealthyVolumes[j].Name
	})

	if data.Summary.VolumesFaulted > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityCritical,
			Category:   "storage",
			Resource:   fmt.Sprintf("longhorn-volumes (%d faulted)", data.Summary.VolumesFaulted),
			Title:      fmt.Sprintf("%d Longhorn volumes are faulted", data.Summary.VolumesFaulted),
			Message:    "Faulted volumes have no usable replicas and cause I/O failure for attached VMs.",
			Suggestion: "Check replicas and instance-manager logs in longhorn-system for faulted volumes.",
		})
	}
	if data.Summary.VolumesDegraded > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "storage",
			Resource:   fmt.Sprintf("longhorn-volumes (%d degraded)", data.Summary.VolumesDegraded),
			Title:      fmt.Sprintf("%d Longhorn volumes are degraded", data.Summary.VolumesDegraded),
			Message:    "Degraded volumes are running with fewer healthy replicas than configured.",
			Suggestion: "Check Longhorn node disk space, schedulable status, and replica rebuild errors.",
		})
	}

	return nil
}

func analyzeVMs(raw string, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				RunStrategy string `json:"runStrategy"`
				Running     *bool  `json:"running"`
			} `json:"spec"`
			Status struct {
				PrintableStatus string `json:"printableStatus"`
				Ready           bool   `json:"ready"`
				Conditions      []struct {
					Type               string `json:"type"`
					Status             string `json:"status"`
					Reason             string `json:"reason"`
					Message            string `json:"message"`
					LastTransitionTime string `json:"lastTransitionTime"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.VMsTotal = len(list.Items)

	var shouldRun []string
	for _, item := range list.Items {
		ps := item.Status.PrintableStatus
		switch ps {
		case "Running":
			data.Summary.VMsRunning++
			if !item.Status.Ready {
				data.Summary.VMsAbnormal++
				data.AbnormalVMs = append(data.AbnormalVMs, AbnormalVM{
					Namespace:       item.Metadata.Namespace,
					Name:            item.Metadata.Name,
					PrintableStatus: ps,
					Ready:           false,
					Reason:          findVMFailureReason(item.Status.Conditions),
					RunStrategy:     effectiveRunStrategy(item.Spec.RunStrategy, item.Spec.Running),
				})
			}
		case "Stopped", "Halted":
			if strategy := effectiveRunStrategy(item.Spec.RunStrategy, item.Spec.Running); expectsRunning(strategy) {
				data.Summary.VMsAbnormal++
				data.Summary.VMsShouldBeRunning++
				name := fmt.Sprintf("%s/%s", item.Metadata.Namespace, item.Metadata.Name)
				if since := notReadySince(item.Status.Conditions); since != "" {
					name += " (not ready since " + since + ")"
				}
				shouldRun = append(shouldRun, name)
				data.AbnormalVMs = append(data.AbnormalVMs, AbnormalVM{
					Namespace:       item.Metadata.Namespace,
					Name:            item.Metadata.Name,
					PrintableStatus: ps,
					Ready:           item.Status.Ready,
					RunStrategy:     strategy,
					ShouldBeRunning: true,
					NotReadySince:   notReadySince(item.Status.Conditions),
					Reason: common.DefaultString(findVMFailureReason(item.Status.Conditions),
						fmt.Sprintf("runStrategy %s expects the VM to run", strategy)),
				})
				continue
			}
			data.Summary.VMsStopped++
		default:
			data.Summary.VMsAbnormal++
			data.AbnormalVMs = append(data.AbnormalVMs, AbnormalVM{
				Namespace:       item.Metadata.Namespace,
				Name:            item.Metadata.Name,
				PrintableStatus: common.DefaultString(ps, "Unknown"),
				Ready:           item.Status.Ready,
				Reason:          findVMFailureReason(item.Status.Conditions),
				RunStrategy:     effectiveRunStrategy(item.Spec.RunStrategy, item.Spec.Running),
			})
		}
	}

	sort.Slice(data.AbnormalVMs, func(i, j int) bool {
		if data.AbnormalVMs[i].Namespace != data.AbnormalVMs[j].Namespace {
			return data.AbnormalVMs[i].Namespace < data.AbnormalVMs[j].Namespace
		}
		return data.AbnormalVMs[i].Name < data.AbnormalVMs[j].Name
	})

	if len(shouldRun) > 0 {
		sort.Strings(shouldRun)
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "vm",
			Resource:   fmt.Sprintf("virtualmachines (%d should be running)", len(shouldRun)),
			Title:      fmt.Sprintf("%d VirtualMachines are Stopped although their runStrategy expects them to run", len(shouldRun)),
			Message:    "Examples: " + strings.Join(firstN(shouldRun, 5), ", "),
			Suggestion: "Stopping a VM from Harvester sets runStrategy to Halted, so Always/RerunOnFailure + Stopped means KubeVirt could not (re)start it, or the guest OS shut itself down (RerunOnFailure). Compare the not-ready-since time with the bundle creation/upgrade time to tell new failures from long-stopped VMs, then check virt-launcher pod events and scheduling with sim_diagnostics_vm.",
		})
	}

	examples := make([]string, 0, 5)
	others := 0
	for _, vm := range data.AbnormalVMs {
		if vm.ShouldBeRunning {
			continue
		}
		others++
		if len(examples) < 5 {
			examples = append(examples, fmt.Sprintf("%s/%s (%s)", vm.Namespace, vm.Name, vm.PrintableStatus))
		}
	}
	if others > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "vm",
			Resource:   fmt.Sprintf("virtualmachines (%d abnormal)", others),
			Title:      fmt.Sprintf("%d VirtualMachines are not in Running/Stopped state", others),
			Message:    "Examples: " + strings.Join(examples, "; "),
			Suggestion: "Inspect affected VMs, their virt-launcher pods, and PVC/Volume status.",
		})
	}

	return nil
}

type vmCondition = struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason"`
	Message            string `json:"message"`
	LastTransitionTime string `json:"lastTransitionTime"`
}

// notReadySince returns the lastTransitionTime of a False Ready condition.
func notReadySince(conditions []vmCondition) string {
	for _, c := range conditions {
		if c.Type == "Ready" && c.Status == "False" {
			return c.LastTransitionTime
		}
	}
	return ""
}

func findVMFailureReason(conditions []vmCondition) string {
	for _, c := range conditions {
		if c.Type == "Ready" && c.Status == "False" {
			if c.Message != "" {
				return c.Message
			}
			if c.Reason != "" {
				return c.Reason
			}
		}
	}
	return ""
}

// effectiveRunStrategy resolves spec.runStrategy, falling back to the
// deprecated spec.running field (true = Always, false = Halted).
func effectiveRunStrategy(runStrategy string, running *bool) string {
	if runStrategy != "" {
		return runStrategy
	}
	if running == nil {
		return ""
	}
	if *running {
		return "Always"
	}
	return "Halted"
}

// expectsRunning reports whether KubeVirt is supposed to keep the VM running.
// Manual, Once, and Halted VMs may legitimately be stopped.
func expectsRunning(runStrategy string) bool {
	return runStrategy == "Always" || runStrategy == "RerunOnFailure"
}

func firstN(items []string, n int) []string {
	if len(items) <= n {
		return items
	}
	return append(items[:n:n], fmt.Sprintf("(+%d more)", len(items)-n))
}

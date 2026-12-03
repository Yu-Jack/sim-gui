package vm

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	corev1 "k8s.io/api/core/v1"
)

// parseVMPods fills data.Pods and records the spec of every unscheduled Pending pod in pendingSpecs.
func parseVMPods(harvRaw, kvRaw string, data *VMInspectorData, report *common.DiagnosticReport, podNames map[string]struct{}, pendingSpecs map[string]corev1.PodSpec) error {
	type podList struct {
		Items []struct {
			Metadata struct {
				Name              string `json:"name"`
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			Spec   corev1.PodSpec `json:"spec"`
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
			return fmt.Errorf("parse virt-launcher pods: %w", err)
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
			if p.Phase == "Pending" && p.NodeName == "" {
				pendingSpecs[p.Name] = item.Spec
			}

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

package overview

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeNodes(raw string, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
			Spec struct {
				Unschedulable bool `json:"unschedulable"`
				Taints        []struct {
					Key    string `json:"key"`
					Effect string `json:"effect"`
				} `json:"taints"`
			} `json:"spec"`
			Status struct {
				NodeInfo struct {
					KubeletVersion string `json:"kubeletVersion"`
					OSImage        string `json:"osImage"`
					KernelVersion  string `json:"kernelVersion"`
				} `json:"nodeInfo"`
				Conditions []struct {
					Type    string `json:"type"`
					Status  string `json:"status"`
					Reason  string `json:"reason"`
					Message string `json:"message"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	for _, item := range list.Items {
		node := NodeOverview{
			Name:           item.Metadata.Name,
			Unschedulable:  item.Spec.Unschedulable,
			Roles:          extractNodeRoles(item.Metadata.Labels),
			KubeletVersion: item.Status.NodeInfo.KubeletVersion,
			OSImage:        item.Status.NodeInfo.OSImage,
			KernelVersion:  item.Status.NodeInfo.KernelVersion,
			Pressures:      []string{},
			Taints:         []string{},
		}

		if data.KubernetesVersion == "" && node.KubeletVersion != "" {
			data.KubernetesVersion = node.KubeletVersion
		}

		for _, t := range item.Spec.Taints {
			node.Taints = append(node.Taints, fmt.Sprintf("%s:%s", t.Key, t.Effect))
		}

		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				node.Ready = c.Status == "True"
				if !node.Ready {
					node.ReadyMessage = c.Message
					if node.ReadyMessage == "" {
						node.ReadyMessage = c.Reason
					}
				}
			} else if strings.HasSuffix(c.Type, "Pressure") && c.Status == "True" {
				node.Pressures = append(node.Pressures, c.Type)
			}
		}

		data.Nodes = append(data.Nodes, node)
		data.Summary.NodesTotal++
		if node.Ready {
			data.Summary.NodesReady++
		} else {
			data.Summary.NodesNotReady++
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "node",
				Resource:   "node/" + node.Name,
				Title:      "Node is NotReady",
				Message:    common.DefaultString(node.ReadyMessage, "Node Ready condition is not True"),
				Suggestion: fmt.Sprintf("Check kubelet.log, rke2-server.log, and kernel.log under nodes/%s/logs/ in the extracted bundle.", node.Name),
			})
		}

		if node.Unschedulable {
			data.Summary.NodesUnschedulable++
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "node",
				Resource:   "node/" + node.Name,
				Title:      "Node is unschedulable (cordoned)",
				Message:    "Node has spec.unschedulable=true; check if maintenance mode or an upgrade drain is in progress.",
				Suggestion: "Verify node annotations/taints and active Harvester Upgrade CRs.",
			})
		}

		if len(node.Pressures) > 0 {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "node",
				Resource:   "node/" + node.Name,
				Title:      fmt.Sprintf("Node pressure detected: %s", strings.Join(node.Pressures, ", ")),
				Message:    fmt.Sprintf("Node %s reports active pressure conditions (%s).", node.Name, strings.Join(node.Pressures, ", ")),
				Suggestion: fmt.Sprintf("Inspect disk/memory usage on node %s and check kubelet eviction logs.", node.Name),
			})
		}
	}

	sort.Slice(data.Nodes, func(i, j int) bool { return data.Nodes[i].Name < data.Nodes[j].Name })
	return nil
}

func extractNodeRoles(labels map[string]string) []string {
	roles := []string{}
	for k := range labels {
		if strings.HasPrefix(k, "node-role.kubernetes.io/") {
			role := strings.TrimPrefix(k, "node-role.kubernetes.io/")
			if role != "" {
				roles = append(roles, role)
			}
		}
	}
	sort.Strings(roles)
	return roles
}

type podContainerStatus struct {
	Name         string `json:"name"`
	Ready        bool   `json:"ready"`
	RestartCount int    `json:"restartCount"`
	State        struct {
		Waiting *struct {
			Reason string `json:"reason"`
		} `json:"waiting"`
		Running *struct {
			StartedAt string `json:"startedAt"`
		} `json:"running"`
		Terminated *struct {
			Reason   string `json:"reason"`
			ExitCode int    `json:"exitCode"`
		} `json:"terminated"`
	} `json:"state"`
	LastState struct {
		Terminated *struct {
			Reason     string `json:"reason"`
			ExitCode   int    `json:"exitCode"`
			FinishedAt string `json:"finishedAt"`
		} `json:"terminated"`
	} `json:"lastState"`
}

// lastRestart returns the time and reason of the most recent container restart.
// lastState.terminated.finishedAt is when the previous instance died; when it
// is missing, the current instance's startedAt approximates the restart time.
func lastRestart(statuses ...[]podContainerStatus) (at time.Time, reason string) {
	for _, list := range statuses {
		for _, cs := range list {
			if cs.RestartCount == 0 {
				continue
			}
			var ts, why string
			if t := cs.LastState.Terminated; t != nil {
				ts = t.FinishedAt
				why = common.DefaultString(t.Reason, fmt.Sprintf("ExitCode:%d", t.ExitCode))
			}
			if ts == "" && cs.State.Running != nil {
				ts = cs.State.Running.StartedAt
			}
			parsed, err := time.Parse(time.RFC3339, ts)
			if err != nil || !parsed.After(at) {
				continue
			}
			at = parsed
			reason = why
			if reason != "" {
				reason = cs.Name + ": " + reason
			}
		}
	}
	return at, reason
}

// describeRestartAge renders how long before the bundle was created a restart
// happened, e.g. "3d4h before bundle". Empty when either time is unknown.
func describeRestartAge(restart, bundle time.Time) string {
	if restart.IsZero() || bundle.IsZero() {
		return ""
	}
	d := bundle.Sub(restart)
	if d < 0 {
		return "after bundle creation"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	switch {
	case days > 0:
		return fmt.Sprintf("%dd%dh before bundle", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh%dm before bundle", hours, int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dm before bundle", int(d.Minutes()))
	}
}

func analyzePods(raw string, bundleCreatedAt time.Time, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				NodeName string `json:"nodeName"`
			} `json:"spec"`
			Status struct {
				Phase                 string               `json:"phase"`
				Reason                string               `json:"reason"`
				InitContainerStatuses []podContainerStatus `json:"initContainerStatuses"`
				ContainerStatuses     []podContainerStatus `json:"containerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.PodsTotal = len(list.Items)
	criticalPods := 0
	warningPods := 0

	for _, item := range list.Items {
		phase := item.Status.Phase
		if phase == "Succeeded" {
			continue
		}

		totalContainers := len(item.Status.ContainerStatuses)
		readyContainers := 0
		restarts := 0
		reason := item.Status.Reason
		unhealthy := false
		isCritical := false

		for _, cs := range item.Status.InitContainerStatuses {
			restarts += cs.RestartCount
			if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" && cs.State.Waiting.Reason != "PodInitializing" {
				unhealthy = true
				reason = "Init:" + cs.State.Waiting.Reason
				if common.IsCriticalPodReason(cs.State.Waiting.Reason) {
					isCritical = true
				}
			}
			if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
				unhealthy = true
				reason = "Init:" + common.DefaultString(cs.State.Terminated.Reason, fmt.Sprintf("ExitCode:%d", cs.State.Terminated.ExitCode))
				isCritical = true
			}
		}

		for _, cs := range item.Status.ContainerStatuses {
			if cs.Ready {
				readyContainers++
			}
			restarts += cs.RestartCount
			if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
				unhealthy = true
				if reason == "" {
					reason = cs.State.Waiting.Reason
				}
				if common.IsCriticalPodReason(cs.State.Waiting.Reason) {
					isCritical = true
				}
			}
			if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
				unhealthy = true
				if reason == "" {
					reason = common.DefaultString(cs.State.Terminated.Reason, fmt.Sprintf("ExitCode:%d", cs.State.Terminated.ExitCode))
				}
				isCritical = true
			}
			if cs.LastState.Terminated != nil && cs.LastState.Terminated.Reason == "OOMKilled" && cs.RestartCount > 0 {
				unhealthy = true
				if reason == "" {
					reason = "OOMKilled"
				}
			}
		}

		if phase == "Failed" || phase == "Unknown" || phase == "Pending" {
			unhealthy = true
			if phase == "Failed" {
				isCritical = true
			}
		} else if phase == "Running" && totalContainers > 0 && readyContainers < totalContainers {
			unhealthy = true
			if reason == "" {
				reason = "NotReady"
			}
		} else if restarts >= highRestartThreshold {
			unhealthy = true
			if reason == "" {
				reason = "HighRestarts"
			}
		}

		if !unhealthy {
			continue
		}

		if reason == "" {
			reason = phase
		}

		pod := UnhealthyPod{
			Namespace:  item.Metadata.Namespace,
			Name:       item.Metadata.Name,
			Phase:      phase,
			Reason:     reason,
			Restarts:   restarts,
			NodeName:   item.Spec.NodeName,
			ReadyCount: fmt.Sprintf("%d/%d", readyContainers, totalContainers),
		}
		if at, why := lastRestart(item.Status.InitContainerStatuses, item.Status.ContainerStatuses); !at.IsZero() {
			pod.LastRestartAt = at.UTC().Format(time.RFC3339)
			pod.LastRestartReason = why
			pod.LastRestartAge = describeRestartAge(at, bundleCreatedAt)
		}
		data.UnhealthyPods = append(data.UnhealthyPods, pod)
		if isCritical {
			criticalPods++
		} else {
			warningPods++
		}
	}

	sort.Slice(data.UnhealthyPods, func(i, j int) bool {
		if data.UnhealthyPods[i].Namespace != data.UnhealthyPods[j].Namespace {
			return data.UnhealthyPods[i].Namespace < data.UnhealthyPods[j].Namespace
		}
		return data.UnhealthyPods[i].Name < data.UnhealthyPods[j].Name
	})

	data.Summary.PodsUnhealthy = len(data.UnhealthyPods)

	if len(data.UnhealthyPods) > 0 {
		sev := common.SeverityWarning
		if criticalPods > 0 {
			sev = common.SeverityCritical
		}
		examples := make([]string, 0, 5)
		for i, p := range data.UnhealthyPods {
			if i >= 5 {
				break
			}
			ex := fmt.Sprintf("%s/%s (%s, restarts=%d", p.Namespace, p.Name, p.Reason, p.Restarts)
			if p.LastRestartAt != "" {
				ex += ", last restart " + p.LastRestartAt
				if p.LastRestartAge != "" {
					ex += " / " + p.LastRestartAge
				}
			}
			examples = append(examples, ex+")")
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   sev,
			Category:   "pod",
			Resource:   fmt.Sprintf("pods (%d unhealthy)", len(data.UnhealthyPods)),
			Title:      fmt.Sprintf("%d unhealthy pods detected (%d critical, %d warning)", len(data.UnhealthyPods), criticalPods, warningPods),
			Message:    "Examples: " + strings.Join(examples, "; "),
			Suggestion: "Inspect pod logs in logs/<namespace>/<pod>.log or describe failing pods via kubectl.",
		})
	}

	return nil
}

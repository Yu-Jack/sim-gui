package overview

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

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

func analyzePods(raw string, data *OverviewData, report *common.DiagnosticReport) error {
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
				Phase                 string `json:"phase"`
				Reason                string `json:"reason"`
				InitContainerStatuses []struct {
					Name         string `json:"name"`
					Ready        bool   `json:"ready"`
					RestartCount int    `json:"restartCount"`
					State        struct {
						Waiting *struct {
							Reason string `json:"reason"`
						} `json:"waiting"`
						Terminated *struct {
							Reason   string `json:"reason"`
							ExitCode int    `json:"exitCode"`
						} `json:"terminated"`
					} `json:"state"`
				} `json:"initContainerStatuses"`
				ContainerStatuses []struct {
					Name         string `json:"name"`
					Ready        bool   `json:"ready"`
					RestartCount int    `json:"restartCount"`
					State        struct {
						Waiting *struct {
							Reason string `json:"reason"`
						} `json:"waiting"`
						Terminated *struct {
							Reason   string `json:"reason"`
							ExitCode int    `json:"exitCode"`
						} `json:"terminated"`
					} `json:"state"`
					LastState struct {
						Terminated *struct {
							Reason string `json:"reason"`
						} `json:"terminated"`
					} `json:"lastState"`
				} `json:"containerStatuses"`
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
			examples = append(examples, fmt.Sprintf("%s/%s (%s, restarts=%d)", p.Namespace, p.Name, p.Reason, p.Restarts))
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

	data.Summary.VMsTotal = len(list.Items)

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
				})
			}
		case "Stopped", "Halted":
			data.Summary.VMsStopped++
		default:
			data.Summary.VMsAbnormal++
			data.AbnormalVMs = append(data.AbnormalVMs, AbnormalVM{
				Namespace:       item.Metadata.Namespace,
				Name:            item.Metadata.Name,
				PrintableStatus: common.DefaultString(ps, "Unknown"),
				Ready:           item.Status.Ready,
				Reason:          findVMFailureReason(item.Status.Conditions),
			})
		}
	}

	sort.Slice(data.AbnormalVMs, func(i, j int) bool {
		if data.AbnormalVMs[i].Namespace != data.AbnormalVMs[j].Namespace {
			return data.AbnormalVMs[i].Namespace < data.AbnormalVMs[j].Namespace
		}
		return data.AbnormalVMs[i].Name < data.AbnormalVMs[j].Name
	})

	if len(data.AbnormalVMs) > 0 {
		examples := make([]string, 0, 5)
		for i, vm := range data.AbnormalVMs {
			if i >= 5 {
				break
			}
			examples = append(examples, fmt.Sprintf("%s/%s (%s)", vm.Namespace, vm.Name, vm.PrintableStatus))
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityWarning,
			Category:   "vm",
			Resource:   fmt.Sprintf("virtualmachines (%d abnormal)", len(data.AbnormalVMs)),
			Title:      fmt.Sprintf("%d VirtualMachines are not in Running/Stopped state", len(data.AbnormalVMs)),
			Message:    "Examples: " + strings.Join(examples, "; "),
			Suggestion: "Inspect affected VMs, their virt-launcher pods, and PVC/Volume status.",
		})
	}

	return nil
}

func findVMFailureReason(conditions []struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason"`
	Message string `json:"message"`
}) string {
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

func analyzeUpgrades(raw string, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string            `json:"name"`
				Namespace string            `json:"namespace"`
				Labels    map[string]string `json:"labels"`
			} `json:"metadata"`
			Spec struct {
				Version string `json:"version"`
			} `json:"spec"`
			Status struct {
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

	data.Summary.UpgradesTotal = len(list.Items)

	for _, item := range list.Items {
		state := item.Metadata.Labels["harvesterhci.io/upgradeState"]
		completed := false
		failed := false
		message := ""

		for _, c := range item.Status.Conditions {
			if c.Type == "Completed" {
				if c.Status == "True" {
					completed = true
				} else if c.Status == "False" {
					failed = true
					message = common.DefaultString(c.Message, c.Reason)
				}
			}
			if c.Status == "False" && message == "" && (c.Message != "" || c.Reason != "") {
				message = fmt.Sprintf("%s: %s", c.Type, common.DefaultString(c.Message, c.Reason))
			}
		}

		if state == "" {
			if completed {
				state = "Succeeded"
			} else if failed {
				state = "Failed"
			} else {
				state = "InProgress"
			}
		}

		if strings.EqualFold(state, "Failed") {
			failed = true
		}

		u := UpgradeOverview{
			Namespace: item.Metadata.Namespace,
			Name:      item.Metadata.Name,
			Version:   item.Spec.Version,
			State:     state,
			Completed: completed,
			Failed:    failed,
			Message:   message,
		}
		data.Upgrades = append(data.Upgrades, u)

		if failed {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade to %s failed (%s)", u.Version, u.State),
				Message:    common.DefaultString(u.Message, "Upgrade Completed condition is False"),
				Suggestion: "Check upgrade CR status.nodeStatuses, system-upgrade-controller jobs, and upgrade logs.",
			})
		} else if !completed {
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityInfo,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade to %s in progress (%s)", u.Version, u.State),
				Message:    common.DefaultString(u.Message, "Upgrade has not reached Completed=True"),
				Suggestion: "Check nodeStatuses on the Upgrade CR to see which stage/node is active.",
			})
		}
	}

	sort.Slice(data.Upgrades, func(i, j int) bool {
		if cmp := compareTargetVersions(data.Upgrades[i].Version, data.Upgrades[j].Version); cmp != 0 {
			return cmp > 0
		}
		return data.Upgrades[i].Name > data.Upgrades[j].Name
	})

	return nil
}

type parsedVersion struct {
	nums []int
	pre  string
	ok   bool
}

func parseTargetVersion(raw string) parsedVersion {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	pre := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	if s == "" {
		return parsedVersion{}
	}
	parts := strings.Split(s, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return parsedVersion{}
		}
		nums = append(nums, n)
	}
	return parsedVersion{nums: nums, pre: pre, ok: true}
}

func compareTargetVersions(a, b string) int {
	pa, pb := parseTargetVersion(a), parseTargetVersion(b)
	if pa.ok != pb.ok {
		if pa.ok {
			return 1
		}
		return -1
	}
	if !pa.ok {
		return strings.Compare(a, b)
	}
	maxLen := len(pa.nums)
	if len(pb.nums) > maxLen {
		maxLen = len(pb.nums)
	}
	for i := 0; i < maxLen; i++ {
		va, vb := 0, 0
		if i < len(pa.nums) {
			va = pa.nums[i]
		}
		if i < len(pb.nums) {
			vb = pb.nums[i]
		}
		if va != vb {
			if va > vb {
				return 1
			}
			return -1
		}
	}
	// Stable release ranks higher than pre-release of the same version.
	if (pa.pre == "") != (pb.pre == "") {
		if pa.pre == "" {
			return 1
		}
		return -1
	}
	return strings.Compare(pa.pre, pb.pre)
}

func analyzeWarningEvents(raw string, data *OverviewData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Namespace         string `json:"namespace"`
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			Reason         string `json:"reason"`
			Message        string `json:"message"`
			Count          int    `json:"count"`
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

	data.Summary.WarningEventsTotal = len(list.Items)

	events := make([]WarningEventOverview, 0, len(list.Items))
	for _, item := range list.Items {
		ts := item.LastTimestamp
		if ts == "" {
			ts = item.EventTime
		}
		if ts == "" {
			ts = item.Metadata.CreationTimestamp
		}
		count := item.Count
		if count == 0 {
			count = 1
		}
		events = append(events, WarningEventOverview{
			Namespace:     item.Metadata.Namespace,
			Reason:        item.Reason,
			InvolvedKind:  item.InvolvedObject.Kind,
			InvolvedName:  item.InvolvedObject.Name,
			Message:       strings.TrimSpace(item.Message),
			Count:         count,
			LastTimestamp: ts,
		})
	}

	// Sort newest first
	sort.Slice(events, func(i, j int) bool {
		if events[i].LastTimestamp != events[j].LastTimestamp {
			return events[i].LastTimestamp > events[j].LastTimestamp
		}
		return events[i].Count > events[j].Count
	})

	if len(events) > maxWarningEvents {
		data.RecentWarningEvents = events[:maxWarningEvents]
	} else {
		data.RecentWarningEvents = events
	}

	if len(events) > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityInfo,
			Category:   "event",
			Resource:   fmt.Sprintf("events (%d warnings)", len(events)),
			Title:      fmt.Sprintf("%d Warning events found in cluster", len(events)),
			Message:    fmt.Sprintf("Latest: [%s] %s/%s - %s", events[0].Reason, events[0].InvolvedKind, events[0].InvolvedName, events[0].Message),
			Suggestion: "Review recent Warning events to correlate timestamps with node/pod logs.",
		})
	}

	return nil
}

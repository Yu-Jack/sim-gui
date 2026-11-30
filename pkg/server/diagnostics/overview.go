package diagnostics

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

const (
	highRestartThreshold = 5
	maxWarningEvents     = 30
)

type OverviewSummary struct {
	NodesTotal         int `json:"nodesTotal"`
	NodesReady         int `json:"nodesReady"`
	NodesNotReady      int `json:"nodesNotReady"`
	NodesUnschedulable int `json:"nodesUnschedulable"`
	PodsTotal          int `json:"podsTotal"`
	PodsUnhealthy      int `json:"podsUnhealthy"`
	VolumesTotal       int `json:"volumesTotal"`
	VolumesHealthy     int `json:"volumesHealthy"`
	VolumesDegraded    int `json:"volumesDegraded"`
	VolumesFaulted     int `json:"volumesFaulted"`
	VolumesDetached    int `json:"volumesDetached"`
	VMsTotal           int `json:"vmsTotal"`
	VMsRunning         int `json:"vmsRunning"`
	VMsStopped         int `json:"vmsStopped"`
	VMsAbnormal        int `json:"vmsAbnormal"`
	UpgradesTotal      int `json:"upgradesTotal"`
	WarningEventsTotal int `json:"warningEventsTotal"`
}

type NodeOverview struct {
	Name           string   `json:"name"`
	Ready          bool     `json:"ready"`
	Unschedulable  bool     `json:"unschedulable"`
	Roles          []string `json:"roles"`
	KubeletVersion string   `json:"kubeletVersion"`
	OSImage        string   `json:"osImage"`
	Pressures      []string `json:"pressures"`
	Taints         []string `json:"taints"`
	ReadyMessage   string   `json:"readyMessage,omitempty"`
}

type UnhealthyPod struct {
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	Phase      string `json:"phase"`
	Reason     string `json:"reason"`
	Restarts   int    `json:"restarts"`
	NodeName   string `json:"nodeName"`
	ReadyCount string `json:"readyCount"`
}

type UnhealthyVolume struct {
	Name         string `json:"name"`
	State        string `json:"state"`
	Robustness   string `json:"robustness"`
	NodeID       string `json:"nodeID"`
	PVCName      string `json:"pvcName,omitempty"`
	PVCNamespace string `json:"pvcNamespace,omitempty"`
	Size         string `json:"size,omitempty"`
}

type AbnormalVM struct {
	Namespace       string `json:"namespace"`
	Name            string `json:"name"`
	PrintableStatus string `json:"printableStatus"`
	Ready           bool   `json:"ready"`
	Reason          string `json:"reason,omitempty"`
}

type UpgradeOverview struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	State     string `json:"state"`
	Completed bool   `json:"completed"`
	Failed    bool   `json:"failed"`
	Message   string `json:"message,omitempty"`
}

type WarningEventOverview struct {
	Namespace     string `json:"namespace"`
	Reason        string `json:"reason"`
	InvolvedKind  string `json:"involvedKind"`
	InvolvedName  string `json:"involvedName"`
	Message       string `json:"message"`
	Count         int    `json:"count"`
	LastTimestamp string `json:"lastTimestamp"`
}

type OverviewData struct {
	HarvesterVersion    string                 `json:"harvesterVersion,omitempty"`
	KubernetesVersion   string                 `json:"kubernetesVersion,omitempty"`
	Summary             OverviewSummary        `json:"summary"`
	Nodes               []NodeOverview         `json:"nodes"`
	UnhealthyPods       []UnhealthyPod         `json:"unhealthyPods"`
	UnhealthyVolumes    []UnhealthyVolume      `json:"unhealthyVolumes"`
	AbnormalVMs         []AbnormalVM           `json:"abnormalVMs"`
	Upgrades            []UpgradeOverview      `json:"upgrades"`
	RecentWarningEvents []WarningEventOverview `json:"recentWarningEvents"`
}

// RunOverview runs concurrent kubectl queries plus bundle metadata inspection
// to produce a fast, structured cluster health triage report.
func RunOverview(exec executor.Executor, version model.Version, workspaceName string) (*DiagnosticReport, error) {
	report := &DiagnosticReport{
		Module:        "overview",
		Workspace:     workspaceName,
		VersionID:     version.ID,
		GeneratedAt:   time.Now().UTC(),
		Findings:      []Finding{},
		BundleContext: InspectBundleContext(version),
	}

	data := &OverviewData{
		Nodes:               []NodeOverview{},
		UnhealthyPods:       []UnhealthyPod{},
		UnhealthyVolumes:    []UnhealthyVolume{},
		AbnormalVMs:         []AbnormalVM{},
		Upgrades:            []UpgradeOverview{},
		RecentWarningEvents: []WarningEventOverview{},
	}

	if report.BundleContext != nil && report.BundleContext.Metadata != nil {
		data.KubernetesVersion = report.BundleContext.Metadata.KubernetesVersion
	}

	type kubectlResult struct {
		stdout string
		stderr string
		err    error
	}

	var (
		nodesRes      kubectlResult
		namespacesRes kubectlResult
		podsRes       kubectlResult
		volumesRes    kubectlResult
		vmsRes        kubectlResult
		upgradesRes   kubectlResult
		eventsRes     kubectlResult
		settingRes    kubectlResult
	)

	var wg sync.WaitGroup
	run := func(dst *kubectlResult, args ...string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dst.stdout, dst.stderr, dst.err = utils.ExecKubectl(exec, args...)
		}()
	}

	run(&nodesRes, "get", "nodes", "-o", "json")
	run(&namespacesRes, "get", "namespaces", "-o", "json")
	run(&podsRes, "get", "pods", "-A", "-o", "json")
	run(&volumesRes, "get", "volumes.longhorn.io", "-n", "longhorn-system", "-o", "json")
	run(&vmsRes, "get", "virtualmachines.kubevirt.io", "-A", "-o", "json")
	run(&upgradesRes, "get", "upgrades.harvesterhci.io", "-A", "-o", "json")
	run(&eventsRes, "get", "events", "-A", "--field-selector", "type=Warning", "-o", "json")
	run(&settingRes, "get", "settings.harvesterhci.io", "server-version", "-o", "json")
	wg.Wait()

	// If even `kubectl get nodes` fails completely, the cluster/simulator is unreachable.
	if nodesRes.err != nil && strings.TrimSpace(nodesRes.stdout) == "" {
		return nil, fmt.Errorf("failed to query cluster nodes (is the simulator running?): %v %s", nodesRes.err, strings.TrimSpace(nodesRes.stderr))
	}

	// 1. Harvester server-version setting (optional)
	if settingRes.err == nil && strings.TrimSpace(settingRes.stdout) != "" {
		data.HarvesterVersion = parseHarvesterServerVersion(settingRes.stdout)
	}

	// 1b. Compare cluster namespaces vs collected bundle namespaces
	if namespacesRes.err == nil && strings.TrimSpace(namespacesRes.stdout) != "" && report.BundleContext != nil {
		clusterNS := parseNodeNames(namespacesRes.stdout)
		report.BundleContext.PopulateUncollectedNamespaces(clusterNS)
		if len(report.BundleContext.UncollectedNamespaces) > 0 {
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityInfo,
				Category:   "bundle",
				Resource:   fmt.Sprintf("namespaces (%d/%d collected)", len(report.BundleContext.CollectedNamespaces), len(clusterNS)),
				Title:      fmt.Sprintf("%d cluster namespaces were not collected in this support bundle", len(report.BundleContext.UncollectedNamespaces)),
				Message:    "Uncollected: " + strings.Join(report.BundleContext.UncollectedNamespaces, ", "),
				Suggestion: "Namespaced resources (Pods, VMs, PVCs, NADs, Events) in uncollected namespaces are not present in this bundle.",
			})
		}
	}

	// 2. Nodes
	if err := analyzeNodes(nodesRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("nodes: %v", err))
	}

	// 3. Pods
	if podsRes.err != nil && strings.TrimSpace(podsRes.stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %s", formatKubectlErr(podsRes.err, podsRes.stderr)))
	} else if err := analyzePods(podsRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %v", err))
	}

	// 4. Longhorn Volumes (optional CRD)
	if volumesRes.err != nil && strings.TrimSpace(volumesRes.stdout) == "" {
		if !isMissingResourceErr(volumesRes.stderr, volumesRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %s", formatKubectlErr(volumesRes.err, volumesRes.stderr)))
		}
	} else if err := analyzeLonghornVolumes(volumesRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %v", err))
	}

	// 5. KubeVirt VMs (optional CRD)
	if vmsRes.err != nil && strings.TrimSpace(vmsRes.stdout) == "" {
		if !isMissingResourceErr(vmsRes.stderr, vmsRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("virtualmachines: %s", formatKubectlErr(vmsRes.err, vmsRes.stderr)))
		}
	} else if err := analyzeVMs(vmsRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("virtualmachines: %v", err))
	}

	// 6. Harvester Upgrades (optional CRD)
	if upgradesRes.err != nil && strings.TrimSpace(upgradesRes.stdout) == "" {
		if !isMissingResourceErr(upgradesRes.stderr, upgradesRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %s", formatKubectlErr(upgradesRes.err, upgradesRes.stderr)))
		}
	} else if err := analyzeUpgrades(upgradesRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %v", err))
	}

	// 7. Warning Events
	if eventsRes.err != nil && strings.TrimSpace(eventsRes.stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("events: %s", formatKubectlErr(eventsRes.err, eventsRes.stderr)))
	} else if err := analyzeWarningEvents(eventsRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("events: %v", err))
	}

	// 8. Bundle generation actionable errors
	if report.BundleContext != nil && len(report.BundleContext.ActionableErrorLogs) > 0 {
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityInfo,
			Category:   "bundle",
			Resource:   "bundleGenerationError.log",
			Title:      fmt.Sprintf("%d non-routine errors recorded during bundle generation", len(report.BundleContext.ActionableErrorLogs)),
			Message:    report.BundleContext.ActionableErrorLogs[0],
			Suggestion: "Inspect bundleGenerationError.log in the extracted bundle directory for missing resources or timeouts.",
		})
	}

	// Sort findings: critical -> warning -> info, then by category & resource
	sortFindings(report.Findings)
	report.Counts = countFindings(report.Findings)
	report.Status = computeHealthStatus(report.Counts)
	report.Data = data
	report.Summary = buildOverviewSummaryText(data, report.Counts)

	return report, nil
}

func parseHarvesterServerVersion(raw string) string {
	var s struct {
		Value   string `json:"value"`
		Default string `json:"default"`
	}
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return ""
	}
	if s.Value != "" {
		return s.Value
	}
	return s.Default
}

func analyzeNodes(raw string, data *OverviewData, report *DiagnosticReport) error {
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
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
				Category:   "node",
				Resource:   "node/" + node.Name,
				Title:      "Node is NotReady",
				Message:    defaultString(node.ReadyMessage, "Node Ready condition is not True"),
				Suggestion: fmt.Sprintf("Check kubelet.log, rke2-server.log, and kernel.log under nodes/%s/logs/ in the extracted bundle.", node.Name),
			})
		}

		if node.Unschedulable {
			data.Summary.NodesUnschedulable++
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityWarning,
				Category:   "node",
				Resource:   "node/" + node.Name,
				Title:      "Node is unschedulable (cordoned)",
				Message:    "Node has spec.unschedulable=true; check if maintenance mode or an upgrade drain is in progress.",
				Suggestion: "Verify node annotations/taints and active Harvester Upgrade CRs.",
			})
		}

		if len(node.Pressures) > 0 {
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityWarning,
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

func analyzePods(raw string, data *OverviewData, report *DiagnosticReport) error {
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
				if isCriticalPodReason(cs.State.Waiting.Reason) {
					isCritical = true
				}
			}
			if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
				unhealthy = true
				reason = "Init:" + defaultString(cs.State.Terminated.Reason, fmt.Sprintf("ExitCode:%d", cs.State.Terminated.ExitCode))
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
				if isCriticalPodReason(cs.State.Waiting.Reason) {
					isCritical = true
				}
			}
			if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
				unhealthy = true
				if reason == "" {
					reason = defaultString(cs.State.Terminated.Reason, fmt.Sprintf("ExitCode:%d", cs.State.Terminated.ExitCode))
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
		sev := SeverityWarning
		if criticalPods > 0 {
			sev = SeverityCritical
		}
		examples := make([]string, 0, 5)
		for i, p := range data.UnhealthyPods {
			if i >= 5 {
				break
			}
			examples = append(examples, fmt.Sprintf("%s/%s (%s, restarts=%d)", p.Namespace, p.Name, p.Reason, p.Restarts))
		}
		report.Findings = append(report.Findings, Finding{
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

func isCriticalPodReason(reason string) bool {
	switch reason {
	case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError", "CreateContainerError", "OOMKilled", "RunContainerError":
		return true
	default:
		return false
	}
}

func analyzeLonghornVolumes(raw string, data *OverviewData, report *DiagnosticReport) error {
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
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityCritical,
			Category:   "storage",
			Resource:   fmt.Sprintf("longhorn-volumes (%d faulted)", data.Summary.VolumesFaulted),
			Title:      fmt.Sprintf("%d Longhorn volumes are faulted", data.Summary.VolumesFaulted),
			Message:    "Faulted volumes have no usable replicas and cause I/O failure for attached VMs.",
			Suggestion: "Check replicas and instance-manager logs in longhorn-system for faulted volumes.",
		})
	}
	if data.Summary.VolumesDegraded > 0 {
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityWarning,
			Category:   "storage",
			Resource:   fmt.Sprintf("longhorn-volumes (%d degraded)", data.Summary.VolumesDegraded),
			Title:      fmt.Sprintf("%d Longhorn volumes are degraded", data.Summary.VolumesDegraded),
			Message:    "Degraded volumes are running with fewer healthy replicas than configured.",
			Suggestion: "Check Longhorn node disk space, schedulable status, and replica rebuild errors.",
		})
	}

	return nil
}

func analyzeVMs(raw string, data *OverviewData, report *DiagnosticReport) error {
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
				PrintableStatus: defaultString(ps, "Unknown"),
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
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityWarning,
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

func analyzeUpgrades(raw string, data *OverviewData, report *DiagnosticReport) error {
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
					message = defaultString(c.Message, c.Reason)
				}
			}
			if c.Status == "False" && message == "" && (c.Message != "" || c.Reason != "") {
				message = fmt.Sprintf("%s: %s", c.Type, defaultString(c.Message, c.Reason))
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
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade to %s failed (%s)", u.Version, u.State),
				Message:    defaultString(u.Message, "Upgrade Completed condition is False"),
				Suggestion: "Check upgrade CR status.nodeStatuses, system-upgrade-controller jobs, and upgrade logs.",
			})
		} else if !completed {
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityInfo,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade to %s in progress (%s)", u.Version, u.State),
				Message:    defaultString(u.Message, "Upgrade has not reached Completed=True"),
				Suggestion: "Check nodeStatuses on the Upgrade CR to see which stage/node is active.",
			})
		}
	}

	return nil
}

func analyzeWarningEvents(raw string, data *OverviewData, report *DiagnosticReport) error {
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
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityInfo,
			Category:   "event",
			Resource:   fmt.Sprintf("events (%d warnings)", len(events)),
			Title:      fmt.Sprintf("%d Warning events found in cluster", len(events)),
			Message:    fmt.Sprintf("Latest: [%s] %s/%s - %s", events[0].Reason, events[0].InvolvedKind, events[0].InvolvedName, events[0].Message),
			Suggestion: "Review recent Warning events to correlate timestamps with node/pod logs.",
		})
	}

	return nil
}

func sortFindings(findings []Finding) {
	rank := func(s Severity) int {
		switch s {
		case SeverityCritical:
			return 0
		case SeverityWarning:
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(findings, func(i, j int) bool {
		ri, rj := rank(findings[i].Severity), rank(findings[j].Severity)
		if ri != rj {
			return ri < rj
		}
		if findings[i].Category != findings[j].Category {
			return findings[i].Category < findings[j].Category
		}
		return findings[i].Resource < findings[j].Resource
	})
}

func countFindings(findings []Finding) FindingCounts {
	var c FindingCounts
	for _, f := range findings {
		switch f.Severity {
		case SeverityCritical:
			c.Critical++
		case SeverityWarning:
			c.Warning++
		default:
			c.Info++
		}
	}
	return c
}

func computeHealthStatus(counts FindingCounts) HealthStatus {
	if counts.Critical > 0 {
		return HealthStatusCritical
	}
	if counts.Warning > 0 {
		return HealthStatusDegraded
	}
	return HealthStatusHealthy
}

func buildOverviewSummaryText(data *OverviewData, counts FindingCounts) string {
	return fmt.Sprintf(
		"Nodes %d/%d ready, %d/%d pods unhealthy, %d degraded / %d faulted Longhorn volumes, %d/%d VMs abnormal, %d warning events (%d critical, %d warning findings).",
		data.Summary.NodesReady, data.Summary.NodesTotal,
		data.Summary.PodsUnhealthy, data.Summary.PodsTotal,
		data.Summary.VolumesDegraded, data.Summary.VolumesFaulted,
		data.Summary.VMsAbnormal, data.Summary.VMsTotal,
		data.Summary.WarningEventsTotal,
		counts.Critical, counts.Warning,
	)
}

func defaultString(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func formatKubectlErr(err error, stderr string) string {
	s := strings.TrimSpace(stderr)
	if s != "" {
		return s
	}
	if err != nil {
		return err.Error()
	}
	return "unknown error"
}

func isMissingResourceErr(stderr string, err error) bool {
	combined := strings.ToLower(stderr)
	if err != nil {
		combined += " " + strings.ToLower(err.Error())
	}
	return strings.Contains(combined, "the server doesn't have a resource type") ||
		strings.Contains(combined, "could not find the requested resource") ||
		strings.Contains(combined, "no matches for kind")
}

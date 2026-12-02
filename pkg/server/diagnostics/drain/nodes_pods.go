package drain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func analyzeDrainNodes(raw, targetNode string, data *DrainDiagnosticsData, report *common.DiagnosticReport, drainingNodes map[string]bool) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name        string            `json:"name"`
				Annotations map[string]string `json:"annotations"`
			} `json:"metadata"`
			Spec struct {
				Unschedulable bool `json:"unschedulable"`
			} `json:"spec"`
			Status struct {
				Conditions []struct {
					Type   string `json:"type"`
					Status string `json:"status"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return fmt.Errorf("cannot parse node data: %w", err)
	}
	if list.Items == nil {
		return fmt.Errorf("node data is not a valid list")
	}

	for _, item := range list.Items {
		if targetNode != "" && item.Metadata.Name != targetNode {
			continue
		}
		ready := false
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				ready = c.Status == "True"
			}
		}
		drainReq := strings.EqualFold(item.Metadata.Annotations["harvesterhci.io/drain-requested"], "true")
		drainForced := strings.EqualFold(item.Metadata.Annotations["harvesterhci.io/drain-forced"], "true")
		maintStatus := item.Metadata.Annotations["harvesterhci.io/maintain-status"]

		ns := DrainNodeStatus{
			Name:           item.Metadata.Name,
			Ready:          ready,
			Unschedulable:  item.Spec.Unschedulable,
			DrainRequested: drainReq,
			DrainForced:    drainForced,
			MaintainStatus: maintStatus,
		}
		data.Nodes = append(data.Nodes, ns)

		isActiveMaintenance := ns.MaintainStatus != "" && !strings.EqualFold(ns.MaintainStatus, "completed")
		if ns.Unschedulable || ns.DrainRequested || isActiveMaintenance {
			drainingNodes[ns.Name] = true
			data.Summary.NodesDrainingOrCordoned++
			if ns.DrainRequested || isActiveMaintenance {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityWarning,
					Category:   "drain",
					Resource:   "node/" + ns.Name,
					Title:      fmt.Sprintf("Node %s is cordoned/draining (%s)", ns.Name, common.DefaultString(ns.MaintainStatus, "unschedulable")),
					Message:    fmt.Sprintf("unschedulable=%v, drain-requested=%v, drain-forced=%v", ns.Unschedulable, ns.DrainRequested, ns.DrainForced),
					Suggestion: "Check Last Healthy Replica blockers, zero-disruption PDBs, and stuck VM migrations below.",
				})
			}
		}
	}

	sort.Slice(data.Nodes, func(i, j int) bool { return data.Nodes[i].Name < data.Nodes[j].Name })
	return nil
}

func analyzeDrainPods(raw, targetNode string, drainingNodes map[string]bool, data *DrainDiagnosticsData) {
	var list struct {
		Items []struct {
			Metadata struct {
				Name            string `json:"name"`
				Namespace       string `json:"namespace"`
				OwnerReferences []struct {
					Kind string `json:"kind"`
				} `json:"ownerReferences"`
			} `json:"metadata"`
			Spec struct {
				NodeName string `json:"nodeName"`
			} `json:"spec"`
			Status struct {
				Phase string `json:"phase"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return
	}

	nodePodCounts := map[string]int{}
	for _, item := range list.Items {
		if item.Status.Phase == "Succeeded" || item.Status.Phase == "Failed" || item.Spec.NodeName == "" {
			continue
		}
		if targetNode != "" && item.Spec.NodeName != targetNode {
			continue
		}
		if targetNode == "" && !drainingNodes[item.Spec.NodeName] {
			continue
		}
		ownerKind := ""
		isDaemonSet := false
		for _, ref := range item.Metadata.OwnerReferences {
			ownerKind = ref.Kind
			if ref.Kind == "DaemonSet" {
				isDaemonSet = true
				break
			}
		}
		if isDaemonSet {
			continue
		}
		nodePodCounts[item.Spec.NodeName]++
		data.UnevictedPods = append(data.UnevictedPods, DrainBlockingPod{
			Namespace: item.Metadata.Namespace,
			Name:      item.Metadata.Name,
			NodeName:  item.Spec.NodeName,
			OwnerKind: ownerKind,
			Phase:     item.Status.Phase,
		})
	}

	for i := range data.Nodes {
		data.Nodes[i].ActivePods = nodePodCounts[data.Nodes[i].Name]
	}
	data.Summary.UnevictedPods = len(data.UnevictedPods)
	sort.Slice(data.UnevictedPods, func(i, j int) bool {
		if data.UnevictedPods[i].NodeName != data.UnevictedPods[j].NodeName {
			return data.UnevictedPods[i].NodeName < data.UnevictedPods[j].NodeName
		}
		return data.UnevictedPods[i].Name < data.UnevictedPods[j].Name
	})
}

func isDaemonSetPod(refs []metav1.OwnerReference) bool {
	for _, ref := range refs {
		if ref.Kind == "DaemonSet" {
			return true
		}
	}
	return false
}

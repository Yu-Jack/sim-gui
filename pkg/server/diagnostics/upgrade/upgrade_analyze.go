package upgrade

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

func analyzeUpgradeCRs(raw string, data *UpgradeDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name              string            `json:"name"`
				Namespace         string            `json:"namespace"`
				CreationTimestamp string            `json:"creationTimestamp"`
				Labels            map[string]string `json:"labels"`
			} `json:"metadata"`
			Spec struct {
				Version string `json:"version"`
			} `json:"spec"`
			Status struct {
				PreviousVersion string             `json:"previousVersion"`
				Conditions      []UpgradeCondition `json:"conditions"`
				NodeStatuses    map[string]struct {
					State   string `json:"state"`
					Reason  string `json:"reason"`
					Message string `json:"message"`
				} `json:"nodeStatuses"`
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

		for _, c := range item.Status.Conditions {
			if c.Type == "Completed" {
				if c.Status == "True" {
					completed = true
				} else if c.Status == "False" {
					failed = true
				}
			}
			if c.Status == "False" && c.Type != "Completed" {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityWarning,
					Category:   "upgrade",
					Resource:   fmt.Sprintf("upgrade/%s/%s", item.Metadata.Namespace, item.Metadata.Name),
					Title:      fmt.Sprintf("Upgrade condition %s is False", c.Type),
					Message:    common.DefaultString(c.Message, common.DefaultString(c.Reason, "Condition status is False")),
					Suggestion: "Check harvester-system upgrade controller logs and corresponding Jobs.",
				})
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

		nodeStatuses := make([]UpgradeNodeStatus, 0, len(item.Status.NodeStatuses))
		for nodeName, ns := range item.Status.NodeStatuses {
			nodeStatuses = append(nodeStatuses, UpgradeNodeStatus{
				NodeName: nodeName,
				State:    ns.State,
				Reason:   ns.Reason,
				Message:  ns.Message,
			})
			lowerState := strings.ToLower(ns.State)
			if strings.Contains(lowerState, "fail") {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityCritical,
					Category:   "upgrade",
					Resource:   fmt.Sprintf("upgrade-node/%s", nodeName),
					Title:      fmt.Sprintf("Node %s upgrade failed (%s)", nodeName, ns.State),
					Message:    common.DefaultString(ns.Message, common.DefaultString(ns.Reason, "Node upgrade reported failure")),
					Suggestion: fmt.Sprintf("Check apply-* job logs in cattle-system and nodes/%s/logs/ for node %s.", nodeName, nodeName),
				})
			} else if !completed && ns.State != "" && !strings.EqualFold(ns.State, "Succeeded") && !strings.EqualFold(ns.State, "Images preloaded") {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityInfo,
					Category:   "upgrade",
					Resource:   fmt.Sprintf("upgrade-node/%s", nodeName),
					Title:      fmt.Sprintf("Node %s currently in %s stage", nodeName, ns.State),
					Message:    common.DefaultString(ns.Message, fmt.Sprintf("Upgrade %s node stage is %s", item.Metadata.Name, ns.State)),
					Suggestion: "If stuck in Pre-draining, check non-migratable VMs, PDBs, or degraded Longhorn volumes.",
				})
			}
		}
		sort.Slice(nodeStatuses, func(i, j int) bool { return nodeStatuses[i].NodeName < nodeStatuses[j].NodeName })

		u := UpgradeDetail{
			Namespace:       item.Metadata.Namespace,
			Name:            item.Metadata.Name,
			TargetVersion:   item.Spec.Version,
			PreviousVersion: item.Status.PreviousVersion,
			State:           state,
			Completed:       completed,
			Failed:          failed,
			CreationTime:    item.Metadata.CreationTimestamp,
			Conditions:      item.Status.Conditions,
			NodeStatuses:    nodeStatuses,
		}
		if u.Conditions == nil {
			u.Conditions = []UpgradeCondition{}
		}
		data.Upgrades = append(data.Upgrades, u)

		if failed {
			data.Summary.UpgradesFailed++
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade %s (%s → %s) failed", u.Name, common.DefaultString(u.PreviousVersion, "?"), u.TargetVersion),
				Message:    fmt.Sprintf("Upgrade state is %s.", u.State),
				Suggestion: "Inspect failed conditions, nodeStatuses, and failed Jobs below.",
			})
		} else if !completed {
			data.Summary.UpgradesActive++
		}
	}

	sort.Slice(data.Upgrades, func(i, j int) bool {
		return data.Upgrades[i].CreationTime > data.Upgrades[j].CreationTime
	})

	return nil
}

func analyzeUpgradeV2Plans(raw string, data *UpgradeDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				Version string `json:"version"`
			} `json:"spec"`
			Status struct {
				CurrentPhase string             `json:"currentPhase"`
				Conditions   []UpgradeCondition `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.UpgradeV2PlansTotal = len(list.Items)
	for _, item := range list.Items {
		p := UpgradeV2PlanInfo{
			Namespace:    item.Metadata.Namespace,
			Name:         item.Metadata.Name,
			Version:      item.Spec.Version,
			CurrentPhase: item.Status.CurrentPhase,
			Conditions:   item.Status.Conditions,
		}
		if p.Conditions == nil {
			p.Conditions = []UpgradeCondition{}
		}
		data.UpgradeV2Plans = append(data.UpgradeV2Plans, p)

		for _, c := range p.Conditions {
			if c.Status == "False" && (c.Type == "Available" || c.Type == "Progressing" || c.Type == "Completed") {
				report.Findings = append(report.Findings, common.Finding{
					Severity:   common.SeverityWarning,
					Category:   "upgrade-v2",
					Resource:   fmt.Sprintf("upgradeplan/%s/%s", p.Namespace, p.Name),
					Title:      fmt.Sprintf("UpgradePlan %s (%s) condition %s=False", p.Name, common.DefaultString(p.CurrentPhase, "Unknown"), c.Type),
					Message:    common.DefaultString(c.Message, common.DefaultString(c.Reason, "Condition is False")),
					Suggestion: "Check harvester-upgrade-manager pod logs in harvester-system.",
				})
			}
		}
	}
	return nil
}

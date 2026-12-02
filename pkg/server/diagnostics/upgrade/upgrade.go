package upgrade

import (
	"encoding/json"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type UpgradeCondition = common.KubeCondition

type UpgradeNodeStatus struct {
	NodeName string `json:"nodeName"`
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
	Message  string `json:"message,omitempty"`
}

type UpgradeDetail struct {
	Namespace       string              `json:"namespace"`
	Name            string              `json:"name"`
	TargetVersion   string              `json:"targetVersion"`
	PreviousVersion string              `json:"previousVersion,omitempty"`
	State           string              `json:"state"`
	Completed       bool                `json:"completed"`
	Failed          bool                `json:"failed"`
	CreationTime    string              `json:"creationTime,omitempty"`
	Conditions      []UpgradeCondition  `json:"conditions"`
	NodeStatuses    []UpgradeNodeStatus `json:"nodeStatuses"`
}

type UpgradePlanInfo struct {
	Name       string   `json:"name"`
	Version    string   `json:"version,omitempty"`
	LatestHash string   `json:"latestHash,omitempty"`
	Applying   []string `json:"applying,omitempty"`
}

type UpgradeJobInfo struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Active    int    `json:"active"`
	Succeeded int    `json:"succeeded"`
	Failed    int    `json:"failed"`
	Status    string `json:"status"` // Succeeded | Failed | Running | Pending
}

type NonReadyResourceInfo struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace,omitempty"`
	Name      string `json:"name"`
	Message   string `json:"message,omitempty"`
}

type ManagedChartInfo struct {
	Name              string                 `json:"name"`
	Ready             bool                   `json:"ready"`
	ReadyCount        int                    `json:"readyCount"`
	DesiredReady      int                    `json:"desiredReady"`
	NonReadyResources []NonReadyResourceInfo `json:"nonReadyResources"`
	Message           string                 `json:"message,omitempty"`
}

type UpgradeV2PlanInfo struct {
	Namespace    string             `json:"namespace"`
	Name         string             `json:"name"`
	Version      string             `json:"version,omitempty"`
	CurrentPhase string             `json:"currentPhase,omitempty"`
	Conditions   []UpgradeCondition `json:"conditions"`
}

type UpgradeSummary struct {
	UpgradesTotal         int `json:"upgradesTotal"`
	UpgradesFailed        int `json:"upgradesFailed"`
	UpgradesActive        int `json:"upgradesActive"`
	UpgradeV2PlansTotal   int `json:"upgradeV2PlansTotal"`
	ManagedChartsTotal    int `json:"managedChartsTotal"`
	ManagedChartsNotReady int `json:"managedChartsNotReady"`
	PlansTotal            int `json:"plansTotal"`
	JobsTotal             int `json:"jobsTotal"`
	JobsFailed            int `json:"jobsFailed"`
	LogFilesFound         int `json:"logFilesFound"`
}

type UpgradeDiagnosticsData struct {
	Summary         UpgradeSummary      `json:"summary"`
	Upgrades        []UpgradeDetail     `json:"upgrades"`
	UpgradeV2Plans  []UpgradeV2PlanInfo `json:"upgradeV2Plans"`
	ManagedCharts   []ManagedChartInfo  `json:"managedCharts"`
	Plans           []UpgradePlanInfo   `json:"plans"`
	Jobs            []UpgradeJobInfo    `json:"jobs"`
	UpgradeLogFiles []string            `json:"upgradeLogFiles,omitempty"`
}

// RunUpgradeDiagnostics inspects Harvester Upgrade CRs, per-node upgrade/draining states,
// system-upgrade-controller Plans, upgrade Jobs, and local bundle upgrade log files.
func RunUpgradeDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*common.DiagnosticReport, error) {
	report := common.NewReport("upgrade", workspaceName, version)

	data := &UpgradeDiagnosticsData{
		Upgrades:        []UpgradeDetail{},
		UpgradeV2Plans:  []UpgradeV2PlanInfo{},
		ManagedCharts:   []ManagedChartInfo{},
		Plans:           []UpgradePlanInfo{},
		Jobs:            []UpgradeJobInfo{},
		UpgradeLogFiles: []string{},
	}

	var (
		upgradesRes   common.KubectlResult
		upgradeV2Res  common.KubectlResult
		chartsRes     common.KubectlResult
		plansRes      common.KubectlResult
		cattleJobsRes common.KubectlResult
		harvJobsRes   common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&upgradesRes, "get", "upgrades.harvesterhci.io", "-A", "-o", "json")
	batch.Run(&upgradeV2Res, "get", "upgradeplans.management.harvesterhci.io", "-A", "-o", "json")
	batch.Run(&chartsRes, "get", "managedcharts.management.cattle.io", "-n", "fleet-local", "-o", "json")
	batch.Run(&plansRes, "get", "plans.upgrade.cattle.io", "-n", "cattle-system", "-o", "json")
	batch.Run(&cattleJobsRes, "get", "jobs", "-n", "cattle-system", "-o", "json")
	batch.Run(&harvJobsRes, "get", "jobs", "-n", "harvester-system", "-o", "json")
	batch.Wait()

	if upgradesRes.Err != nil && strings.TrimSpace(upgradesRes.Stdout) == "" &&
		cattleJobsRes.Err != nil && strings.TrimSpace(cattleJobsRes.Stdout) == "" &&
		harvJobsRes.Err != nil && strings.TrimSpace(harvJobsRes.Stdout) == "" {
		return nil, fmt.Errorf("failed to query upgrade resources (is the simulator running?): %s", common.FormatKubectlErr(upgradesRes.Err, upgradesRes.Stderr))
	}

	// 1. Harvester Upgrades
	if upgradesRes.Err != nil && strings.TrimSpace(upgradesRes.Stdout) == "" {
		if !common.IsMissingResourceErr(upgradesRes.Stderr, upgradesRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %s", common.FormatKubectlErr(upgradesRes.Err, upgradesRes.Stderr)))
		}
	} else if err := analyzeUpgradeCRs(upgradesRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %v", err))
	}

	// 1b. Upgrade V2 (UpgradePlan, optional CRD)
	if upgradeV2Res.Err != nil && strings.TrimSpace(upgradeV2Res.Stdout) == "" {
		if !common.IsMissingResourceErr(upgradeV2Res.Stderr, upgradeV2Res.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("upgradeplans: %s", common.FormatKubectlErr(upgradeV2Res.Err, upgradeV2Res.Stderr)))
		}
	} else if strings.TrimSpace(upgradeV2Res.Stdout) != "" {
		if err := analyzeUpgradeV2Plans(upgradeV2Res.Stdout, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("upgradeplans: %v", err))
		}
	}

	// 1c. ManagedCharts in fleet-local (optional CRD)
	if chartsRes.Err != nil && strings.TrimSpace(chartsRes.Stdout) == "" {
		if !common.IsMissingResourceErr(chartsRes.Stderr, chartsRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("managedcharts: %s", common.FormatKubectlErr(chartsRes.Err, chartsRes.Stderr)))
		}
	} else if strings.TrimSpace(chartsRes.Stdout) != "" {
		if err := analyzeManagedCharts(chartsRes.Stdout, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("managedcharts: %v", err))
		}
	}

	// 2. System Upgrade Controller Plans
	if plansRes.Err != nil && strings.TrimSpace(plansRes.Stdout) == "" {
		if !common.IsMissingResourceErr(plansRes.Stderr, plansRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("plans: %s", common.FormatKubectlErr(plansRes.Err, plansRes.Stderr)))
		}
	} else if err := analyzeUpgradePlans(plansRes.Stdout, data); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("plans: %v", err))
	}

	// 3. Upgrade Jobs (cattle-system & harvester-system)
	if cattleJobsRes.Err != nil && strings.TrimSpace(cattleJobsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("jobs/cattle-system: %s", common.FormatKubectlErr(cattleJobsRes.Err, cattleJobsRes.Stderr)))
	} else {
		analyzeUpgradeJobs(cattleJobsRes.Stdout, "cattle-system", data, report)
	}
	if harvJobsRes.Err != nil && strings.TrimSpace(harvJobsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("jobs/harvester-system: %s", common.FormatKubectlErr(harvJobsRes.Err, harvJobsRes.Stderr)))
	} else {
		analyzeUpgradeJobs(harvJobsRes.Stdout, "harvester-system", data, report)
	}

	// 4. Local bundle upgrade log files (if extracted)
	if report.BundleContext != nil && report.BundleContext.HasExtractedFiles {
		data.UpgradeLogFiles = findBundleUpgradeLogFiles(report.BundleContext.ExtractedDir)
		data.Summary.LogFilesFound = len(data.UpgradeLogFiles)
	}

	common.FinalizeReport(report, data, fmt.Sprintf(
		"%d Harvester upgrades (%d failed, %d active), %d V2 plans, %d/%d ManagedCharts not ready, %d upgrade jobs (%d failed).",
		data.Summary.UpgradesTotal, data.Summary.UpgradesFailed, data.Summary.UpgradesActive,
		data.Summary.UpgradeV2PlansTotal, data.Summary.ManagedChartsNotReady, data.Summary.ManagedChartsTotal,
		data.Summary.JobsTotal, data.Summary.JobsFailed,
	))

	return report, nil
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

func analyzeManagedCharts(raw string, data *UpgradeDiagnosticsData, report *common.DiagnosticReport) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Summary struct {
					Ready             int `json:"ready"`
					DesiredReady      int `json:"desiredReady"`
					NonReadyResources []struct {
						Name           string `json:"name"`
						Message        string `json:"message"`
						ModifiedStatus []struct {
							Kind      string `json:"kind"`
							Namespace string `json:"namespace"`
							Name      string `json:"name"`
						} `json:"modifiedStatus"`
						NonReadyStatus []struct {
							Kind      string `json:"kind"`
							Namespace string `json:"namespace"`
							Name      string `json:"name"`
							Summary   struct {
								Message []string `json:"message"`
							} `json:"summary"`
						} `json:"nonReadyStatus"`
					} `json:"nonReadyResources"`
				} `json:"summary"`
				Conditions []struct {
					Type    string `json:"type"`
					Status  string `json:"status"`
					Message string `json:"message"`
				} `json:"conditions"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.ManagedChartsTotal = len(list.Items)
	for _, item := range list.Items {
		ready := true
		msg := ""
		for _, c := range item.Status.Conditions {
			if c.Type == "Ready" {
				ready = strings.EqualFold(c.Status, "True")
				msg = c.Message
			}
		}
		if item.Status.Summary.DesiredReady > 0 && item.Status.Summary.Ready < item.Status.Summary.DesiredReady {
			ready = false
		}

		nonReady := []NonReadyResourceInfo{}
		for _, nr := range item.Status.Summary.NonReadyResources {
			if len(nr.NonReadyStatus) > 0 {
				for _, s := range nr.NonReadyStatus {
					nonReady = append(nonReady, NonReadyResourceInfo{
						Kind:      s.Kind,
						Namespace: s.Namespace,
						Name:      s.Name,
						Message:   strings.Join(s.Summary.Message, "; "),
					})
				}
			} else if nr.Name != "" || nr.Message != "" {
				nonReady = append(nonReady, NonReadyResourceInfo{
					Kind:    "Bundle",
					Name:    nr.Name,
					Message: nr.Message,
				})
			}
		}

		mc := ManagedChartInfo{
			Name:              item.Metadata.Name,
			Ready:             ready,
			ReadyCount:        item.Status.Summary.Ready,
			DesiredReady:      item.Status.Summary.DesiredReady,
			NonReadyResources: nonReady,
			Message:           msg,
		}
		data.ManagedCharts = append(data.ManagedCharts, mc)

		if !ready {
			data.Summary.ManagedChartsNotReady++
			detail := common.DefaultString(msg, fmt.Sprintf("%d/%d ready", mc.ReadyCount, mc.DesiredReady))
			if len(nonReady) > 0 {
				detail = fmt.Sprintf("%s/%s (%s): %s", nonReady[0].Kind, nonReady[0].Name, nonReady[0].Namespace, common.DefaultString(nonReady[0].Message, detail))
			}
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityWarning,
				Category:   "managedchart",
				Resource:   "managedchart/fleet-local/" + mc.Name,
				Title:      fmt.Sprintf("ManagedChart %s is NotReady", mc.Name),
				Message:    detail,
				Suggestion: fmt.Sprintf("Inspect kubectl describe managedchart %s -n fleet-local and its nonReadyResources.", mc.Name),
			})
		}
	}

	sort.Slice(data.ManagedCharts, func(i, j int) bool {
		if data.ManagedCharts[i].Ready != data.ManagedCharts[j].Ready {
			return !data.ManagedCharts[i].Ready
		}
		return data.ManagedCharts[i].Name < data.ManagedCharts[j].Name
	})
	return nil
}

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

func analyzeUpgradePlans(raw string, data *UpgradeDiagnosticsData) error {
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Spec struct {
				Version string `json:"version"`
			} `json:"spec"`
			Status struct {
				LatestHash string   `json:"latestHash"`
				Applying   []string `json:"applying"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	data.Summary.PlansTotal = len(list.Items)
	for _, item := range list.Items {
		data.Plans = append(data.Plans, UpgradePlanInfo{
			Name:       item.Metadata.Name,
			Version:    item.Spec.Version,
			LatestHash: item.Status.LatestHash,
			Applying:   item.Status.Applying,
		})
	}
	sort.Slice(data.Plans, func(i, j int) bool { return data.Plans[i].Name < data.Plans[j].Name })
	return nil
}

func analyzeUpgradeJobs(raw, namespace string, data *UpgradeDiagnosticsData, report *common.DiagnosticReport) {
	if strings.TrimSpace(raw) == "" {
		return
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name string `json:"name"`
			} `json:"metadata"`
			Status struct {
				Active    int `json:"active"`
				Succeeded int `json:"succeeded"`
				Failed    int `json:"failed"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return
	}

	for _, item := range list.Items {
		nameLower := strings.ToLower(item.Metadata.Name)
		if namespace == "harvester-system" && !strings.Contains(nameLower, "upgrade") {
			continue
		}
		if namespace == "cattle-system" && !strings.HasPrefix(nameLower, "apply-") && !strings.Contains(nameLower, "upgrade") {
			continue
		}

		status := "Pending"
		switch {
		case item.Status.Failed > 0:
			status = "Failed"
		case item.Status.Active > 0:
			status = "Running"
		case item.Status.Succeeded > 0:
			status = "Succeeded"
		}

		job := UpgradeJobInfo{
			Namespace: namespace,
			Name:      item.Metadata.Name,
			Active:    item.Status.Active,
			Succeeded: item.Status.Succeeded,
			Failed:    item.Status.Failed,
			Status:    status,
		}
		data.Jobs = append(data.Jobs, job)
		data.Summary.JobsTotal++

		if job.Failed > 0 {
			data.Summary.JobsFailed++
			report.Findings = append(report.Findings, common.Finding{
				Severity:   common.SeverityCritical,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("job/%s/%s", namespace, job.Name),
				Title:      fmt.Sprintf("Upgrade job %s failed (%d failed attempts)", job.Name, job.Failed),
				Message:    fmt.Sprintf("Job %s/%s has failed=%d, succeeded=%d, active=%d.", namespace, job.Name, job.Failed, job.Succeeded, job.Active),
				Suggestion: fmt.Sprintf("Inspect logs/%s/%s*.log in the extracted bundle.", namespace, job.Name),
			})
		}
	}

	sort.Slice(data.Jobs, func(i, j int) bool {
		if data.Jobs[i].Failed != data.Jobs[j].Failed {
			return data.Jobs[i].Failed > data.Jobs[j].Failed
		}
		return data.Jobs[i].Name < data.Jobs[j].Name
	})
}

func findBundleUpgradeLogFiles(extractedDir string) []string {
	files := []string{}
	for _, sub := range []string{"logs/harvester-system", "logs/cattle-system"} {
		dir := filepath.Join(extractedDir, sub)
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			nameLower := strings.ToLower(e.Name())
			if strings.Contains(nameLower, "upgrade") || strings.HasPrefix(nameLower, "apply-") {
				files = append(files, filepath.Join(sub, e.Name()))
			}
		}
	}
	sort.Strings(files)
	if len(files) > 40 {
		files = files[:40]
	}
	return files
}

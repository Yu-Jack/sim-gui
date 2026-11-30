package diagnostics

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

type UpgradeCondition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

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

type UpgradeSummary struct {
	UpgradesTotal   int `json:"upgradesTotal"`
	UpgradesFailed  int `json:"upgradesFailed"`
	UpgradesActive  int `json:"upgradesActive"`
	PlansTotal      int `json:"plansTotal"`
	JobsTotal       int `json:"jobsTotal"`
	JobsFailed      int `json:"jobsFailed"`
	LogFilesFound   int `json:"logFilesFound"`
}

type UpgradeDiagnosticsData struct {
	Summary         UpgradeSummary    `json:"summary"`
	Upgrades        []UpgradeDetail   `json:"upgrades"`
	Plans           []UpgradePlanInfo `json:"plans"`
	Jobs            []UpgradeJobInfo  `json:"jobs"`
	UpgradeLogFiles []string          `json:"upgradeLogFiles,omitempty"`
}

// RunUpgradeDiagnostics inspects Harvester Upgrade CRs, per-node upgrade/draining states,
// system-upgrade-controller Plans, upgrade Jobs, and local bundle upgrade log files.
func RunUpgradeDiagnostics(exec executor.Executor, version model.Version, workspaceName string) (*DiagnosticReport, error) {
	report := &DiagnosticReport{
		Module:        "upgrade",
		Workspace:     workspaceName,
		VersionID:     version.ID,
		GeneratedAt:   time.Now().UTC(),
		Findings:      []Finding{},
		BundleContext: InspectBundleContext(version),
	}

	data := &UpgradeDiagnosticsData{
		Upgrades:        []UpgradeDetail{},
		Plans:           []UpgradePlanInfo{},
		Jobs:            []UpgradeJobInfo{},
		UpgradeLogFiles: []string{},
	}

	type kubectlResult struct {
		stdout string
		stderr string
		err    error
	}

	var (
		upgradesRes   kubectlResult
		plansRes      kubectlResult
		cattleJobsRes kubectlResult
		harvJobsRes   kubectlResult
	)

	var wg sync.WaitGroup
	run := func(dst *kubectlResult, args ...string) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dst.stdout, dst.stderr, dst.err = utils.ExecKubectl(exec, args...)
		}()
	}

	run(&upgradesRes, "get", "upgrades.harvesterhci.io", "-A", "-o", "json")
	run(&plansRes, "get", "plans.upgrade.cattle.io", "-n", "cattle-system", "-o", "json")
	run(&cattleJobsRes, "get", "jobs", "-n", "cattle-system", "-o", "json")
	run(&harvJobsRes, "get", "jobs", "-n", "harvester-system", "-o", "json")
	wg.Wait()

	if upgradesRes.err != nil && strings.TrimSpace(upgradesRes.stdout) == "" &&
		cattleJobsRes.err != nil && strings.TrimSpace(cattleJobsRes.stdout) == "" &&
		harvJobsRes.err != nil && strings.TrimSpace(harvJobsRes.stdout) == "" {
		return nil, fmt.Errorf("failed to query upgrade resources (is the simulator running?): %s", formatKubectlErr(upgradesRes.err, upgradesRes.stderr))
	}

	// 1. Harvester Upgrades
	if upgradesRes.err != nil && strings.TrimSpace(upgradesRes.stdout) == "" {
		if !isMissingResourceErr(upgradesRes.stderr, upgradesRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %s", formatKubectlErr(upgradesRes.err, upgradesRes.stderr)))
		}
	} else if err := analyzeUpgradeCRs(upgradesRes.stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %v", err))
	}

	// 2. System Upgrade Controller Plans
	if plansRes.err != nil && strings.TrimSpace(plansRes.stdout) == "" {
		if !isMissingResourceErr(plansRes.stderr, plansRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("plans: %s", formatKubectlErr(plansRes.err, plansRes.stderr)))
		}
	} else if err := analyzeUpgradePlans(plansRes.stdout, data); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("plans: %v", err))
	}

	// 3. Upgrade Jobs (cattle-system & harvester-system)
	analyzeUpgradeJobs(cattleJobsRes.stdout, "cattle-system", data, report)
	analyzeUpgradeJobs(harvJobsRes.stdout, "harvester-system", data, report)

	// 4. Local bundle upgrade log files (if extracted)
	if report.BundleContext != nil && report.BundleContext.HasExtractedFiles {
		data.UpgradeLogFiles = findBundleUpgradeLogFiles(report.BundleContext.ExtractedDir)
		data.Summary.LogFilesFound = len(data.UpgradeLogFiles)
	}

	sortFindings(report.Findings)
	report.Counts = countFindings(report.Findings)
	report.Status = computeHealthStatus(report.Counts)
	report.Data = data
	report.Summary = fmt.Sprintf(
		"%d Harvester upgrades (%d failed, %d active), %d SUC plans, %d upgrade jobs (%d failed), %d upgrade log files in bundle.",
		data.Summary.UpgradesTotal, data.Summary.UpgradesFailed, data.Summary.UpgradesActive,
		data.Summary.PlansTotal, data.Summary.JobsTotal, data.Summary.JobsFailed, data.Summary.LogFilesFound,
	)

	return report, nil
}

func analyzeUpgradeCRs(raw string, data *UpgradeDiagnosticsData, report *DiagnosticReport) error {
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
				report.Findings = append(report.Findings, Finding{
					Severity:   SeverityWarning,
					Category:   "upgrade",
					Resource:   fmt.Sprintf("upgrade/%s/%s", item.Metadata.Namespace, item.Metadata.Name),
					Title:      fmt.Sprintf("Upgrade condition %s is False", c.Type),
					Message:    defaultString(c.Message, defaultString(c.Reason, "Condition status is False")),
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
				report.Findings = append(report.Findings, Finding{
					Severity:   SeverityCritical,
					Category:   "upgrade",
					Resource:   fmt.Sprintf("upgrade-node/%s", nodeName),
					Title:      fmt.Sprintf("Node %s upgrade failed (%s)", nodeName, ns.State),
					Message:    defaultString(ns.Message, defaultString(ns.Reason, "Node upgrade reported failure")),
					Suggestion: fmt.Sprintf("Check apply-* job logs in cattle-system and nodes/%s/logs/ for node %s.", nodeName, nodeName),
				})
			} else if !completed && ns.State != "" && !strings.EqualFold(ns.State, "Succeeded") && !strings.EqualFold(ns.State, "Images preloaded") {
				report.Findings = append(report.Findings, Finding{
					Severity:   SeverityInfo,
					Category:   "upgrade",
					Resource:   fmt.Sprintf("upgrade-node/%s", nodeName),
					Title:      fmt.Sprintf("Node %s currently in %s stage", nodeName, ns.State),
					Message:    defaultString(ns.Message, fmt.Sprintf("Upgrade %s node stage is %s", item.Metadata.Name, ns.State)),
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
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
				Category:   "upgrade",
				Resource:   fmt.Sprintf("upgrade/%s/%s", u.Namespace, u.Name),
				Title:      fmt.Sprintf("Harvester upgrade %s (%s → %s) failed", u.Name, defaultString(u.PreviousVersion, "?"), u.TargetVersion),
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

func analyzeUpgradeJobs(raw, namespace string, data *UpgradeDiagnosticsData, report *DiagnosticReport) {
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
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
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

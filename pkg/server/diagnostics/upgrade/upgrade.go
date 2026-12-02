package upgrade

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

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

	// 1. Harvester Upgrades (V1 & V2) and ManagedCharts
	runOptionalAnalyzer(report, "upgrades", upgradesRes, false, func(raw string) error {
		return analyzeUpgradeCRs(raw, data, report)
	})
	runOptionalAnalyzer(report, "upgradeplans", upgradeV2Res, true, func(raw string) error {
		return analyzeUpgradeV2Plans(raw, data, report)
	})
	runOptionalAnalyzer(report, "managedcharts", chartsRes, true, func(raw string) error {
		return analyzeManagedCharts(raw, data, report)
	})

	// 2. System Upgrade Controller Plans
	runOptionalAnalyzer(report, "plans", plansRes, false, func(raw string) error {
		return analyzeUpgradePlans(raw, data)
	})

	// 3. Upgrade Jobs (cattle-system & harvester-system)
	for _, jobQuery := range []struct {
		namespace string
		res       common.KubectlResult
	}{
		{namespace: "cattle-system", res: cattleJobsRes},
		{namespace: "harvester-system", res: harvJobsRes},
	} {
		label := "jobs/" + jobQuery.namespace
		if jobQuery.res.Err != nil && strings.TrimSpace(jobQuery.res.Stdout) == "" {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s: %s", label, common.FormatKubectlErr(jobQuery.res.Err, jobQuery.res.Stderr)))
		} else if err := analyzeUpgradeJobs(jobQuery.res.Stdout, jobQuery.namespace, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s: %v", label, err))
		}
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

func runOptionalAnalyzer(
	report *common.DiagnosticReport,
	label string,
	res common.KubectlResult,
	skipEmptyStdout bool,
	analyze func(raw string) error,
) {
	stdout := strings.TrimSpace(res.Stdout)
	if res.Err != nil && stdout == "" {
		if !common.IsMissingResourceErr(res.Stderr, res.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s: %s", label, common.FormatKubectlErr(res.Err, res.Stderr)))
		}
		return
	}
	if skipEmptyStdout && stdout == "" {
		return
	}
	if err := analyze(res.Stdout); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("%s: %v", label, err))
	}
}

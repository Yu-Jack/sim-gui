package overview

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

// RunOverview runs concurrent kubectl queries plus bundle metadata inspection
// to produce a fast, structured cluster health triage report.
func RunOverview(exec executor.Executor, version model.Version, workspaceName string) (*common.DiagnosticReport, error) {
	report := common.NewReport("overview", workspaceName, version)

	data := &OverviewData{
		Nodes:                 []NodeOverview{},
		UnhealthyPods:         []UnhealthyPod{},
		UnhealthyVolumes:      []UnhealthyVolume{},
		AbnormalVMs:           []AbnormalVM{},
		Upgrades:              []UpgradeOverview{},
		RecentWarningEvents:   []WarningEventOverview{},
		CPUModels:             []CPUModelCompatibility{},
		UncollectedNamespaces: []UncollectedNamespaceImpact{},
	}

	if report.BundleContext != nil && report.BundleContext.Metadata != nil {
		data.KubernetesVersion = report.BundleContext.Metadata.KubernetesVersion
	}

	var (
		nodesRes      common.KubectlResult
		namespacesRes common.KubectlResult
		podsRes       common.KubectlResult
		volumesRes    common.KubectlResult
		vmsRes        common.KubectlResult
		upgradesRes   common.KubectlResult
		eventsRes     common.KubectlResult
		settingRes    common.KubectlResult
		kubevirtRes   common.KubectlResult
		pvRes         common.KubectlResult
	)

	batch := common.NewKubectlBatch(exec)
	batch.Run(&nodesRes, "get", "nodes", "-o", "json")
	batch.Run(&namespacesRes, "get", "namespaces", "-o", "json")
	batch.Run(&podsRes, "get", "pods", "-A", "-o", "json")
	batch.Run(&volumesRes, "get", "volumes.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&vmsRes, "get", "virtualmachines.kubevirt.io", "-A", "-o", "json")
	batch.Run(&upgradesRes, "get", "upgrades.harvesterhci.io", "-A", "-o", "json")
	batch.Run(&eventsRes, "get", "events", "-A", "--field-selector", "type=Warning", "-o", "json")
	batch.Run(&settingRes, "get", "settings.harvesterhci.io", "server-version", "-o", "json")
	batch.Run(&pvRes, "get", "persistentvolumes", "-o", "json")
	batch.Run(&kubevirtRes, "get", "kubevirt.kubevirt.io", "kubevirt", "-n", "harvester-system", "-o", "json")
	batch.Wait()

	// If even `kubectl get nodes` fails completely, the cluster/simulator is unreachable.
	if nodesRes.Err != nil && strings.TrimSpace(nodesRes.Stdout) == "" {
		return nil, fmt.Errorf("failed to query cluster nodes (is the simulator running?): %v %s", nodesRes.Err, strings.TrimSpace(nodesRes.Stderr))
	}

	// 1. Harvester server-version setting (optional)
	if settingRes.Err == nil && strings.TrimSpace(settingRes.Stdout) != "" {
		data.HarvesterVersion = parseHarvesterServerVersion(settingRes.Stdout)
	}

	// 1b. Compare cluster namespaces vs collected bundle namespaces
	if namespacesRes.Err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("namespaces: %s", common.FormatKubectlErr(namespacesRes.Err, namespacesRes.Stderr)))
	} else if strings.TrimSpace(namespacesRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, "namespaces: query returned no data")
	} else {
		clusterNS := common.ParseMetadataNames(namespacesRes.Stdout)
		inventoryComplete := len(clusterNS) > 0
		for _, namespace := range clusterNS {
			inventoryComplete = inventoryComplete && strings.TrimSpace(namespace) != ""
		}
		if !inventoryComplete {
			report.Warnings = append(report.Warnings, "namespaces: query returned an incomplete namespace inventory")
		} else if report.BundleContext != nil {
			report.BundleContext.PopulateUncollectedNamespaces(clusterNS)
		}
	}
	if pvRes.Err != nil && strings.TrimSpace(pvRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("persistentvolumes: %s", common.FormatKubectlErr(pvRes.Err, pvRes.Stderr)))
	}
	if err := analyzeUncollectedNamespaces(report.BundleContext, pvRes.Stdout, volumesRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("uncollected namespaces: %v", err))
	}

	// 2. Nodes
	if err := analyzeNodes(nodesRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("nodes: %v", err))
	}

	// 3. Pods
	if podsRes.Err != nil && strings.TrimSpace(podsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %s", common.FormatKubectlErr(podsRes.Err, podsRes.Stderr)))
	} else if err := analyzePods(podsRes.Stdout, bundleCreatedAt(report.BundleContext), data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %v", err))
	}

	// 4. Longhorn Volumes (optional CRD)
	if volumesRes.Err != nil && strings.TrimSpace(volumesRes.Stdout) == "" {
		if !common.IsMissingResourceErr(volumesRes.Stderr, volumesRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %s", common.FormatKubectlErr(volumesRes.Err, volumesRes.Stderr)))
		}
	} else if err := analyzeLonghornVolumes(volumesRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("longhorn volumes: %v", err))
	}

	// 5. KubeVirt VMs (optional CRD)
	if vmsRes.Err != nil && strings.TrimSpace(vmsRes.Stdout) == "" {
		if !common.IsMissingResourceErr(vmsRes.Stderr, vmsRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("virtualmachines: %s", common.FormatKubectlErr(vmsRes.Err, vmsRes.Stderr)))
		}
	} else if err := analyzeVMs(vmsRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("virtualmachines: %v", err))
	}

	// 5b. CPU model compatibility (needs nodes + VMs + optional KubeVirt CR)
	analyzeCPUModelSection(nodesRes, vmsRes, kubevirtRes, data, report)

	// 6. Harvester Upgrades (optional CRD)
	if upgradesRes.Err != nil && strings.TrimSpace(upgradesRes.Stdout) == "" {
		if !common.IsMissingResourceErr(upgradesRes.Stderr, upgradesRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %s", common.FormatKubectlErr(upgradesRes.Err, upgradesRes.Stderr)))
		}
	} else if err := analyzeUpgrades(upgradesRes.Stdout, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("upgrades: %v", err))
	}

	// 7. Warning Events
	if eventsRes.Err != nil && strings.TrimSpace(eventsRes.Stdout) == "" {
		report.Warnings = append(report.Warnings, fmt.Sprintf("events: %s", common.FormatKubectlErr(eventsRes.Err, eventsRes.Stderr)))
	} else if err := analyzeWarningEvents(eventsRes.Stdout, bundleCreatedAt(report.BundleContext), data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("events: %v", err))
	}

	// 8. Bundle generation actionable errors
	if report.BundleContext != nil && len(report.BundleContext.ActionableErrorLogs) > 0 {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityInfo,
			Category:   "bundle",
			Resource:   "bundleGenerationError.log",
			Title:      fmt.Sprintf("%d non-routine errors recorded during bundle generation", len(report.BundleContext.ActionableErrorLogs)),
			Message:    report.BundleContext.ActionableErrorLogs[0],
			Suggestion: "Inspect bundleGenerationError.log in the extracted bundle directory for missing resources or timeouts.",
		})
	}

	common.FinalizeReport(report, data, buildOverviewSummaryText(data, common.CountFindings(report.Findings)))
	return report, nil
}

func analyzeCPUModelSection(nodesRes, vmsRes, kubevirtRes common.KubectlResult, data *OverviewData, report *common.DiagnosticReport) {
	if vmsRes.Err != nil && strings.TrimSpace(vmsRes.Stdout) == "" {
		return // already reported (or KubeVirt not installed)
	}
	defaultModel := ""
	if kubevirtRes.Err != nil && strings.TrimSpace(kubevirtRes.Stdout) == "" {
		if !common.IsMissingResourceErr(kubevirtRes.Stderr, kubevirtRes.Err) && !common.IsNotFoundErr(kubevirtRes.Stderr, kubevirtRes.Err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("kubevirt: %s", common.FormatKubectlErr(kubevirtRes.Err, kubevirtRes.Stderr)))
		}
	} else if kv := common.ParseKubeVirtConfig(kubevirtRes.Stdout); kv == nil {
		report.Warnings = append(report.Warnings, "kubevirt: failed to parse KubeVirt CR")
	} else {
		defaultModel = kv.CPUModel
	}
	if err := analyzeCPUModels(nodesRes.Stdout, vmsRes.Stdout, defaultModel, data, report); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("cpu models: %v", err))
	}
}

// bundleCreatedAt returns the support bundle creation time, or zero for runtime
// versions and bundles without usable metadata.
func bundleCreatedAt(ctx *common.BundleContext) time.Time {
	if ctx == nil || ctx.VersionType == string(model.VersionTypeRuntime) {
		return time.Time{}
	}
	return ctx.Metadata.CreatedAt()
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

func buildOverviewSummaryText(data *OverviewData, counts common.FindingCounts) string {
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

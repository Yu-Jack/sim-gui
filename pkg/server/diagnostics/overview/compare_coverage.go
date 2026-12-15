package overview

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

type coverageState uint8

const (
	coverageUnknown coverageState = iota
	coveragePartial
	coverageComplete
)

type coverageAssessment struct {
	state  coverageState
	reason string
}

func assessFindingCoverage(report *common.DiagnosticReport, finding common.Finding) coverageAssessment {
	if report == nil {
		return coverageAssessment{reason: "overview report unavailable"}
	}
	data := overviewData(report)
	if data == nil {
		return coverageAssessment{reason: "overview data unavailable"}
	}
	if hasIncompleteBundleErrors(report) {
		return coverageAssessment{reason: "support bundle reports collection errors"}
	}
	if warnings := findingSourceWarnings(report, finding.Category); len(warnings) > 0 {
		return coverageAssessment{reason: "collection warning: " + strings.Join(warnings, "; ")}
	}

	switch finding.Category {
	case "node":
		return coverageAssessment{state: coverageComplete}
	case "storage":
		return namespaceCoverage(report, "longhorn-system")
	case "upgrade":
		namespace := resourceNamespace(finding.Resource, "upgrade")
		if namespace == "" {
			return coverageAssessment{reason: "upgrade namespace cannot be identified"}
		}
		return namespaceCoverage(report, namespace)
	case "bundle":
		namespace := strings.TrimPrefix(finding.Resource, "namespace/")
		if namespace != finding.Resource && namespace != "" {
			return namespaceCoverage(report, namespace)
		}
		if strings.HasPrefix(finding.Resource, "namespaces (") {
			return allNamespaceCoverage(report)
		}
		return coverageAssessment{reason: "bundle finding has no verifiable collection scope"}
	case "pod", "vm", "event":
		return allNamespaceCoverage(report)
	case "cpu-model":
		if len(data.CPUModels) == 0 {
			return coverageAssessment{reason: "CPU model evidence is unavailable"}
		}
		return allNamespaceCoverage(report)
	default:
		return coverageAssessment{reason: fmt.Sprintf("coverage is not defined for finding category %q", finding.Category)}
	}
}

func findingSourceWarnings(report *common.DiagnosticReport, category string) []string {
	prefixes := map[string][]string{
		"node":      {"nodes:"},
		"pod":       {"pods:"},
		"storage":   {"longhorn volumes:"},
		"vm":        {"virtualmachines:"},
		"cpu-model": {"nodes:", "virtualmachines:", "kubevirt:", "cpu models:"},
		"upgrade":   {"upgrades:"},
		"event":     {"events:"},
	}
	var warnings []string
	for _, warning := range report.Warnings {
		lower := strings.ToLower(warning)
		for _, prefix := range prefixes[category] {
			if strings.HasPrefix(lower, prefix) {
				warnings = append(warnings, warning)
				break
			}
		}
	}
	return warnings
}

func hasIncompleteBundleErrors(report *common.DiagnosticReport) bool {
	ctx := report.BundleContext
	return ctx != nil && ctx.VersionType != "runtime" &&
		(ctx.BundleErrorCount > 0 || len(ctx.ActionableErrorLogs) > 0)
}

func namespaceCoverage(report *common.DiagnosticReport, namespace string) coverageAssessment {
	ctx := report.BundleContext
	if ctx == nil {
		return coverageAssessment{reason: "bundle namespace coverage is unavailable"}
	}
	if ctx.VersionType == "runtime" {
		return coverageAssessment{state: coverageComplete}
	}
	for _, collected := range ctx.CollectedNamespaces {
		if collected == namespace {
			return coverageAssessment{state: coverageComplete}
		}
	}
	if len(ctx.CollectedNamespaces) > 0 || namespaceIsKnownUncollected(report, namespace) {
		return coverageAssessment{
			state:  coveragePartial,
			reason: fmt.Sprintf("namespace %q is not collected in the support bundle", namespace),
		}
	}
	return coverageAssessment{reason: fmt.Sprintf("collection status for namespace %q is unknown", namespace)}
}

func allNamespaceCoverage(report *common.DiagnosticReport) coverageAssessment {
	ctx := report.BundleContext
	if ctx == nil {
		return coverageAssessment{reason: "namespace coverage is unavailable"}
	}
	if hasNamespaceCoverageWarning(report) {
		return coverageAssessment{reason: "namespace inventory query was incomplete"}
	}
	if ctx.VersionType == "runtime" {
		return coverageAssessment{state: coverageComplete}
	}
	if hasKnownUncollectedNamespaces(report) {
		return coverageAssessment{
			state:  coveragePartial,
			reason: "one or more namespaces are not collected in the support bundle",
		}
	}
	if len(ctx.CollectedNamespaces) > 0 {
		return coverageAssessment{state: coverageComplete}
	}
	return coverageAssessment{reason: "support-bundle namespace coverage is not proven complete"}
}

func hasNamespaceCoverageWarning(report *common.DiagnosticReport) bool {
	for _, warning := range report.Warnings {
		if strings.HasPrefix(strings.ToLower(warning), "namespaces:") {
			return true
		}
	}
	return false
}

func hasKnownUncollectedNamespaces(report *common.DiagnosticReport) bool {
	if report.BundleContext != nil && len(report.BundleContext.UncollectedNamespaces) > 0 {
		return true
	}
	data := overviewData(report)
	return data != nil && len(data.UncollectedNamespaces) > 0
}

func namespaceIsKnownUncollected(report *common.DiagnosticReport, namespace string) bool {
	if report.BundleContext != nil {
		for _, uncollected := range report.BundleContext.UncollectedNamespaces {
			if uncollected == namespace {
				return true
			}
		}
	}
	if data := overviewData(report); data != nil {
		for _, uncollected := range data.UncollectedNamespaces {
			if uncollected.Namespace == namespace {
				return true
			}
		}
	}
	return false
}

func resourceNamespace(resource, kind string) string {
	parts := strings.Split(resource, "/")
	if len(parts) != 3 || parts[0] != kind {
		return ""
	}
	return parts[1]
}

func confirmsFindingResolved(finding common.Finding, report *common.DiagnosticReport) bool {
	data := overviewData(report)
	if data == nil {
		return false
	}
	switch finding.Category {
	case "node":
		name := strings.TrimPrefix(finding.Resource, "node/")
		if name == finding.Resource || name == "" {
			return false
		}
		for _, node := range data.Nodes {
			if node.Name != name {
				continue
			}
			switch finding.Title {
			case "Node is NotReady":
				return node.Ready
			case "Node is unschedulable (cordoned)":
				return !node.Unschedulable
			}
			if strings.HasPrefix(finding.Title, "Node pressure detected:") {
				pressures := strings.Split(strings.TrimSpace(strings.TrimPrefix(finding.Title, "Node pressure detected:")), ", ")
				for _, pressure := range pressures {
					if containsString(node.Pressures, pressure) {
						return false
					}
				}
				return len(pressures) > 0
			}
			return false
		}
	case "pod":
		return data.Summary.PodsUnhealthy == 0
	case "storage":
		classified := data.Summary.VolumesHealthy + data.Summary.VolumesDegraded +
			data.Summary.VolumesFaulted + data.Summary.VolumesDetached
		if classified != data.Summary.VolumesTotal {
			return false
		}
		switch {
		case strings.Contains(strings.ToLower(finding.Title), "faulted"):
			return data.Summary.VolumesFaulted == 0
		case strings.Contains(strings.ToLower(finding.Title), "degraded"):
			return data.Summary.VolumesDegraded == 0
		}
	case "vm":
		switch {
		case strings.Contains(finding.Title, "Stopped although their runStrategy"):
			return data.Summary.VMsShouldBeRunning == 0
		case strings.Contains(finding.Title, "not in Running/Stopped state"):
			for _, vm := range data.AbnormalVMs {
				if !vm.ShouldBeRunning {
					return false
				}
			}
			return true
		}
	case "cpu-model":
		model := strings.TrimPrefix(finding.Resource, "cpu-model/")
		for _, compatibility := range data.CPUModels {
			if compatibility.Model == model {
				return len(compatibility.UnsupportedNodes) == 0
			}
		}
	case "upgrade":
		parts := strings.Split(finding.Resource, "/")
		if len(parts) != 3 || parts[0] != "upgrade" {
			return false
		}
		for _, upgrade := range data.Upgrades {
			if upgrade.Namespace == parts[1] && upgrade.Name == parts[2] {
				return upgrade.Completed && !upgrade.Failed
			}
		}
	case "bundle":
		namespace := strings.TrimPrefix(finding.Resource, "namespace/")
		if namespace != finding.Resource && report.BundleContext != nil {
			for _, collected := range report.BundleContext.CollectedNamespaces {
				if collected == namespace {
					return true
				}
			}
		} else if strings.HasPrefix(finding.Resource, "namespaces (") && report.BundleContext != nil {
			return len(report.BundleContext.UncollectedNamespaces) == 0 &&
				len(data.UncollectedNamespaces) == 0
		}
	}
	return false
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

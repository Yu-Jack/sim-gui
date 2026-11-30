package diagnostics

import (
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

type kubectlResult struct {
	stdout string
	stderr string
	err    error
}

// kubectlBatch executes independent kubectl commands concurrently and waits for completion.
type kubectlBatch struct {
	exec executor.Executor
	wg   sync.WaitGroup
}

func newKubectlBatch(exec executor.Executor) *kubectlBatch {
	return &kubectlBatch{exec: exec}
}

func (b *kubectlBatch) Run(dst *kubectlResult, args ...string) {
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		dst.stdout, dst.stderr, dst.err = utils.ExecKubectl(b.exec, args...)
	}()
}

func (b *kubectlBatch) Wait() {
	b.wg.Wait()
}

func newReport(module, workspaceName string, version model.Version) *DiagnosticReport {
	return &DiagnosticReport{
		Module:        module,
		Workspace:     workspaceName,
		VersionID:     version.ID,
		GeneratedAt:   time.Now().UTC(),
		Findings:      []Finding{},
		BundleContext: InspectBundleContext(version),
	}
}

func finalizeReport(report *DiagnosticReport, data any, summary string) {
	sortFindings(report.Findings)
	report.Counts = countFindings(report.Findings)
	report.Status = computeHealthStatus(report.Counts)
	if report.Status == HealthStatusHealthy && len(report.Warnings) > 0 {
		report.Status = HealthStatusUnknown
	}
	report.Data = data
	report.Summary = summary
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

func isCriticalPodReason(reason string) bool {
	switch reason {
	case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError", "CreateContainerError", "OOMKilled", "RunContainerError":
		return true
	default:
		return false
	}
}

// Shared Kubernetes JSON shapes reused across diagnostic modules.
type KubeCondition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type KubeObjectMeta struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace,omitempty"`
	CreationTimestamp string            `json:"creationTimestamp,omitempty"`
	Labels            map[string]string `json:"labels,omitempty"`
	Annotations       map[string]string `json:"annotations,omitempty"`
}

type KubeList[T any] struct {
	Items []T `json:"items"`
}

func parseMetadataNames(raw string) []string {
	var list KubeList[struct {
		Metadata KubeObjectMeta `json:"metadata"`
	}]
	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return nil
	}
	names := make([]string, 0, len(list.Items))
	for _, item := range list.Items {
		names = append(names, item.Metadata.Name)
	}
	sort.Strings(names)
	return names
}

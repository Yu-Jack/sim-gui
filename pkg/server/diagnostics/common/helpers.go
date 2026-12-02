package common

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

type KubectlResult struct {
	Stdout string
	Stderr string
	Err    error
}

// KubectlBatch executes independent kubectl commands concurrently and waits for completion.
type KubectlBatch struct {
	exec executor.Executor
	wg   sync.WaitGroup
}

func NewKubectlBatch(exec executor.Executor) *KubectlBatch {
	return &KubectlBatch{exec: exec}
}

func (b *KubectlBatch) Run(dst *KubectlResult, args ...string) {
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		dst.Stdout, dst.Stderr, dst.Err = utils.ExecKubectl(b.exec, args...)
	}()
}

func (b *KubectlBatch) Wait() {
	b.wg.Wait()
}

func NewReport(module, workspaceName string, version model.Version) *DiagnosticReport {
	return &DiagnosticReport{
		Module:        module,
		Workspace:     workspaceName,
		VersionID:     version.ID,
		GeneratedAt:   time.Now().UTC(),
		Findings:      []Finding{},
		BundleContext: InspectBundleContext(version),
	}
}

func FinalizeReport(report *DiagnosticReport, data any, summary string) {
	SortFindings(report.Findings)
	report.Counts = CountFindings(report.Findings)
	report.Status = ComputeHealthStatus(report.Counts)
	if report.Status == HealthStatusHealthy && len(report.Warnings) > 0 {
		report.Status = HealthStatusUnknown
	}
	report.Data = data
	report.Summary = summary
}

func SortFindings(findings []Finding) {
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

func CountFindings(findings []Finding) FindingCounts {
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

func ComputeHealthStatus(counts FindingCounts) HealthStatus {
	if counts.Critical > 0 {
		return HealthStatusCritical
	}
	if counts.Warning > 0 {
		return HealthStatusDegraded
	}
	return HealthStatusHealthy
}

func DefaultString(val, fallback string) string {
	if strings.TrimSpace(val) != "" {
		return val
	}
	return fallback
}

func FormatKubectlErr(err error, stderr string) string {
	s := strings.TrimSpace(stderr)
	if s != "" {
		return s
	}
	if err != nil {
		return err.Error()
	}
	return "unknown error"
}

func IsMissingResourceErr(stderr string, err error) bool {
	combined := strings.ToLower(stderr)
	if err != nil {
		combined += " " + strings.ToLower(err.Error())
	}
	return strings.Contains(combined, "the server doesn't have a resource type") ||
		strings.Contains(combined, "could not find the requested resource") ||
		strings.Contains(combined, "no matches for kind")
}

// IsNotFoundErr reports whether a kubectl error indicates the specific object
// does not exist (as opposed to a transport, timeout, or RBAC failure).
func IsNotFoundErr(stderr string, err error) bool {
	combined := strings.ToLower(stderr)
	if err != nil {
		combined += " " + strings.ToLower(err.Error())
	}
	return strings.Contains(combined, "notfound") || strings.Contains(combined, "not found")
}

func IsCriticalPodReason(reason string) bool {
	switch reason {
	case "CrashLoopBackOff", "ImagePullBackOff", "ErrImagePull", "CreateContainerConfigError", "CreateContainerError", "OOMKilled", "RunContainerError":
		return true
	default:
		return false
	}
}

func ParseMetadataNames(raw string) []string {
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

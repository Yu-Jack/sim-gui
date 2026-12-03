package common

import (
	"strings"
	"time"
)

// MarkdownData is implemented by each diagnostic module's Data payload
// so FormatMarkdown can render any module without a central type-switch.
type MarkdownData interface {
	WriteMarkdown(b *strings.Builder)
}

type Severity string

const (
	SeverityCritical Severity = "critical"
	SeverityWarning  Severity = "warning"
	SeverityInfo     Severity = "info"
)

type HealthStatus string

const (
	HealthStatusHealthy  HealthStatus = "healthy"
	HealthStatusDegraded HealthStatus = "degraded"
	HealthStatusCritical HealthStatus = "critical"
	HealthStatusUnknown  HealthStatus = "unknown"
)

type Finding struct {
	Severity   Severity `json:"severity"`
	Category   string   `json:"category"`
	Resource   string   `json:"resource,omitempty"`
	Title      string   `json:"title"`
	Message    string   `json:"message"`
	Suggestion string   `json:"suggestion,omitempty"`
}

type FindingCounts struct {
	Critical int `json:"critical"`
	Warning  int `json:"warning"`
	Info     int `json:"info"`
}

type BundleMetadata struct {
	BundleName           string `json:"bundleName,omitempty" yaml:"bundlename"`
	BundleVersion        string `json:"bundleVersion,omitempty" yaml:"bundleversion"`
	KubernetesVersion    string `json:"kubernetesVersion,omitempty" yaml:"kubernetesversion"`
	ProjectNamespaceUUID string `json:"projectNamespaceUUID,omitempty" yaml:"projectnamespaceuuid"`
	BundleCreatedAt      string `json:"bundleCreatedAt,omitempty" yaml:"bundlecreatedat"`
	IssueURL             string `json:"issueURL,omitempty" yaml:"issueurl"`
	IssueDescription     string `json:"issueDescription,omitempty" yaml:"issuedescription"`
}

// CreatedAt parses BundleCreatedAt. It returns the zero time when the metadata
// is missing or the timestamp cannot be parsed.
func (m *BundleMetadata) CreatedAt() time.Time {
	if m == nil {
		return time.Time{}
	}
	v := strings.TrimSpace(m.BundleCreatedAt)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02T15-04-05Z"} {
		if t, err := time.Parse(layout, v); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

type BundleContext struct {
	VersionType           string          `json:"versionType"`
	ExtractedDir          string          `json:"extractedDir,omitempty"`
	HasExtractedFiles     bool            `json:"hasExtractedFiles"`
	HasNodeLogs           bool            `json:"hasNodeLogs"`
	HasPodLogs            bool            `json:"hasPodLogs"`
	Metadata              *BundleMetadata `json:"metadata,omitempty"`
	CollectedNamespaces   []string        `json:"collectedNamespaces,omitempty"`
	UncollectedNamespaces []string        `json:"uncollectedNamespaces,omitempty"`
	BundleErrorCount      int             `json:"bundleErrorCount,omitempty"`
	ActionableErrorLogs   []string        `json:"actionableErrorLogs,omitempty"`
}

// IsNamespaceCollected reports whether namespaced resources for ns were collected.
// For runtime clusters or when collection metadata is unavailable, it returns true.
func (b *BundleContext) IsNamespaceCollected(ns string) bool {
	if b == nil || b.VersionType == "runtime" || len(b.CollectedNamespaces) == 0 {
		return true
	}
	for _, c := range b.CollectedNamespaces {
		if c == ns {
			return true
		}
	}
	return false
}

// PopulateUncollectedNamespaces computes cluster namespaces that were not collected in this support bundle.
func (b *BundleContext) PopulateUncollectedNamespaces(clusterNamespaces []string) {
	if b == nil || b.VersionType == "runtime" || len(b.CollectedNamespaces) == 0 || len(clusterNamespaces) == 0 {
		return
	}
	collected := make(map[string]struct{}, len(b.CollectedNamespaces))
	for _, ns := range b.CollectedNamespaces {
		collected[ns] = struct{}{}
	}
	uncollected := []string{}
	for _, ns := range clusterNamespaces {
		if _, ok := collected[ns]; !ok {
			uncollected = append(uncollected, ns)
		}
	}
	b.UncollectedNamespaces = uncollected
}

type DiagnosticReport struct {
	Module        string         `json:"module"`
	Workspace     string         `json:"workspace"`
	VersionID     string         `json:"versionID"`
	GeneratedAt   time.Time      `json:"generatedAt"`
	Status        HealthStatus   `json:"status"`
	Summary       string         `json:"summary"`
	Counts        FindingCounts  `json:"counts"`
	Findings      []Finding      `json:"findings"`
	BundleContext *BundleContext `json:"bundleContext,omitempty"`
	Data          any            `json:"data,omitempty"`
	Warnings      []string       `json:"warnings,omitempty"`
}

// Shared Kubernetes JSON shapes reused across diagnostic modules.
type KubeCondition struct {
	Type    string `json:"type"`
	Status  string `json:"status"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

type KubeOwnerReference struct {
	APIVersion string `json:"apiVersion,omitempty"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	UID        string `json:"uid,omitempty"`
}

type KubeObjectMeta struct {
	Name              string               `json:"name"`
	Namespace         string               `json:"namespace,omitempty"`
	CreationTimestamp string               `json:"creationTimestamp,omitempty"`
	Labels            map[string]string    `json:"labels,omitempty"`
	Annotations       map[string]string    `json:"annotations,omitempty"`
	OwnerReferences   []KubeOwnerReference `json:"ownerReferences,omitempty"`
}

type KubeList[T any] struct {
	Items []T `json:"items"`
}

type KubeVirtConfigInfo struct {
	CPUModel          string `json:"cpuModel,omitempty"`
	AllowAutoConverge *bool  `json:"allowAutoConverge,omitempty"`
	AllowPostCopy     *bool  `json:"allowPostCopy,omitempty"`
}

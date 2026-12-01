package diagnostics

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

type SchemaParameter struct {
	Name        string `json:"name"`
	In          string `json:"in"` // path or query
	Required    bool   `json:"required"`
	Description string `json:"description"`
	Default     string `json:"default,omitempty"`
}

type ModuleSchema struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Status      string            `json:"status"` // available | planned
	Method      string            `json:"method"`
	Endpoint    string            `json:"endpoint"`
	Description string            `json:"description"`
	Parameters  []SchemaParameter `json:"parameters"`
}

type DiagnosticsSchema struct {
	Version       string         `json:"version"`
	Description   string         `json:"description"`
	Formats       []string       `json:"formats"`
	SkillWorkflow []string       `json:"skillWorkflow"`
	Modules       []ModuleSchema `json:"modules"`
}

func BuildSchema() DiagnosticsSchema {
	commonParams := []SchemaParameter{
		{Name: "name", In: "path", Required: true, Description: "Workspace name (ID)"},
		{Name: "versionID", In: "path", Required: true, Description: "Version ID (e.g., v1, v2)"},
		{Name: "format", In: "query", Required: false, Default: "json", Description: "Response format: json or markdown (also supports Accept: text/markdown)"},
		{Name: "refresh", In: "query", Required: false, Default: "false", Description: "If true, invalidate cached kubectl outputs for this version before running"},
	}

	return DiagnosticsSchema{
		Version:     "v1",
		Description: "Harvester Diagnostics Suite API for fast structured triage and AI Skill integration.",
		Formats:     []string{"json", "markdown"},
		SkillWorkflow: []string{
			"1. List workspaces via GET /api/workspaces to find workspace name and versionID.",
			"2. Call GET /api/workspaces/{name}/versions/{versionID}/diagnostics/overview?format=markdown for fast cluster-wide triage.",
			"3. Inspect findings and bundleContext.extractedDir returned by overview.",
			"4. Drill down into module endpoints (vm, storage, upgrade, network, drain) or search raw logs via diagnostics/logs and inspect surrounding lines via diagnostics/logs/content.",
		},
		Modules: []ModuleSchema{
			{
				ID:          "overview",
				Name:        "Cluster Health Overview",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/overview",
				Description: "Cluster-wide triage summary covering nodes, unhealthy pods, Longhorn volumes, VMs, Harvester upgrades, warning events, and support bundle metadata.",
				Parameters:  commonParams,
			},
			{
				ID:          "vm",
				Name:        "VM 360° Inspector",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/vm",
				Description: "End-to-end VM inspection linking VM, VMI, virt-launcher pods, migrations, PVCs, Longhorn volumes, networks, and events.",
				Parameters: append(append([]SchemaParameter{}, commonParams...),
					SchemaParameter{Name: "namespace", In: "query", Required: true, Description: "VM namespace"},
					SchemaParameter{Name: "vmName", In: "query", Required: true, Description: "VirtualMachine name"},
				),
			},
			{
				ID:          "storage",
				Name:        "Storage / Longhorn Diagnostics",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/storage",
				Description: "Longhorn node disks, volumes, replicas, and PVC/PV binding health.",
				Parameters:  commonParams,
			},
			{
				ID:          "upgrade",
				Name:        "Upgrade Diagnostics",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/upgrade",
				Description: "Harvester Upgrade CR state machine, per-node pre/post-draining status, system-upgrade-controller plans/jobs, and upgrade logs.",
				Parameters:  commonParams,
			},
			{
				ID:          "network",
				Name:        "Network / VLAN Diagnostics",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/network",
				Description: "ClusterNetwork, VlanConfig, VlanStatus, and NetworkAttachmentDefinition consistency checks.",
				Parameters:  commonParams,
			},
			{
				ID:          "drain",
				Name:        "Node Drain / Maintenance Blocker",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/drain",
				Description: "Identifies Maintenance Mode and Node Drain blockers: cordoned/draining nodes, Last Healthy Replica VMs, zero-disruption PDBs, stuck VMIMs, and un-evicted pods.",
				Parameters: append(append([]SchemaParameter{}, commonParams...),
					SchemaParameter{Name: "node", In: "query", Required: false, Description: "Optional node name to scope the drain check"},
				),
			},
			{
				ID:          "vms",
				Name:        "VM Inventory",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/vms",
				Description: "Lists namespaces containing VirtualMachines and their VM names.",
				Parameters: []SchemaParameter{
					{Name: "name", In: "path", Required: true, Description: "Workspace name (ID)"},
					{Name: "versionID", In: "path", Required: true, Description: "Version ID (e.g., v1, v2)"},
					{Name: "refresh", In: "query", Required: false, Default: "false", Description: "If true, invalidate cached kubectl outputs for this version"},
				},
			},
			{
				ID:          "migration-vms",
				Name:        "Migration VM Inventory",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/migration-vms",
				Description: "Lists VirtualMachines that have VirtualMachineInstanceMigration records.",
				Parameters: []SchemaParameter{
					{Name: "name", In: "path", Required: true, Description: "Workspace name (ID)"},
					{Name: "versionID", In: "path", Required: true, Description: "Version ID (e.g., v1, v2)"},
					{Name: "refresh", In: "query", Required: false, Default: "false", Description: "If true, invalidate cached kubectl outputs for this version"},
				},
			},
			{
				ID:          "logs",
				Name:        "Raw Bundle Log Quick Scanner",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/logs",
				Description: "Scans extracted support bundle node logs (kernel, kubelet, rke2-server, containerd) and pod logs for error signatures or custom keywords.",
				Parameters: append(append([]SchemaParameter{}, commonParams...),
					SchemaParameter{Name: "query", In: "query", Required: true, Description: "Case-insensitive keyword or error message to search for"},
					SchemaParameter{Name: "scope", In: "query", Required: false, Default: "all", Description: "Log scope: all, nodes, or pods"},
					SchemaParameter{Name: "node", In: "query", Required: false, Description: "Optional node name filter for node logs"},
					SchemaParameter{Name: "namespace", In: "query", Required: false, Description: "Optional namespace filter for pod logs"},
					SchemaParameter{Name: "pod", In: "query", Required: false, Description: "Optional case-insensitive substring filter on pod log path/filename"},
					SchemaParameter{Name: "maxPerFile", In: "query", Required: false, Default: "15", Description: "Maximum matching lines returned per file (max 50)"},
					SchemaParameter{Name: "maxLineLength", In: "query", Required: false, Default: "0", Description: "Optional max characters per matched line (0 = full untruncated line)"},
				),
			},
			{
				ID:          "logs-content",
				Name:        "Log Content / Context Reader",
				Status:      "available",
				Method:      "GET",
				Endpoint:    "/api/workspaces/{name}/versions/{versionID}/diagnostics/logs/content",
				Description: "Reads trailing lines or a specific line range / surrounding context from a bundle-relative log path, Pod log, or Node log file.",
				Parameters: append(append([]SchemaParameter{}, commonParams...),
					SchemaParameter{Name: "path", In: "query", Required: false, Description: "Bundle-relative log path returned by logs scanner (e.g. logs/<ns>/<pod>/<container>.log or nodes/<node>/logs/kubelet.log)"},
					SchemaParameter{Name: "namespace", In: "query", Required: false, Description: "Pod namespace (use with podName when path is omitted)"},
					SchemaParameter{Name: "podName", In: "query", Required: false, Description: "Pod name (alias: pod; use with namespace when path is omitted)"},
					SchemaParameter{Name: "container", In: "query", Required: false, Description: "Optional container name for multi-container pods"},
					SchemaParameter{Name: "node", In: "query", Required: false, Description: "Node name (use with logFile when path is omitted)"},
					SchemaParameter{Name: "logFile", In: "query", Required: false, Description: "Node log file name (e.g. kubelet.log)"},
					SchemaParameter{Name: "aroundLine", In: "query", Required: false, Description: "1-based line number to center context around"},
					SchemaParameter{Name: "contextLines", In: "query", Required: false, Default: "25", Description: "Lines before and after aroundLine (max 150)"},
					SchemaParameter{Name: "startLine", In: "query", Required: false, Description: "1-based inclusive start line (max 300 lines)"},
					SchemaParameter{Name: "endLine", In: "query", Required: false, Description: "1-based inclusive end line (max 300 lines)"},
					SchemaParameter{Name: "tailLines", In: "query", Required: false, Default: "100", Description: "Trailing lines when neither aroundLine nor startLine/endLine is set (max 300)"},
				),
			},
		},
	}
}

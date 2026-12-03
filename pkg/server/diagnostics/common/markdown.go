package common

import (
	"fmt"
	"strings"
)

// FormatMarkdown renders a DiagnosticReport into concise, structured Markdown
// optimized for both human review and AI Skill / LLM consumption.
func FormatMarkdown(report *DiagnosticReport) string {
	var b strings.Builder

	fmt.Fprintf(&b, "# Harvester Diagnostics: %s\n\n", report.Module)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Version**: `%s`\n", report.Workspace, report.VersionID)
	fmt.Fprintf(&b, "- **Status**: `%s` (Critical: %d, Warning: %d, Info: %d)\n",
		strings.ToUpper(string(report.Status)), report.Counts.Critical, report.Counts.Warning, report.Counts.Info)
	fmt.Fprintf(&b, "- **Generated At**: %s\n", report.GeneratedAt.UTC().Format("2006-01-02T15:04:05Z"))
	fmt.Fprintf(&b, "- **Summary**: %s\n", report.Summary)

	if report.BundleContext != nil {
		b.WriteString("\n## Context\n\n")
		fmt.Fprintf(&b, "- **Version Type**: `%s`\n", report.BundleContext.VersionType)
		if report.BundleContext.Metadata != nil {
			m := report.BundleContext.Metadata
			if m.KubernetesVersion != "" {
				fmt.Fprintf(&b, "- **Kubernetes Version**: `%s`\n", m.KubernetesVersion)
			}
			if m.BundleCreatedAt != "" {
				fmt.Fprintf(&b, "- **Bundle Created At**: `%s`\n", m.BundleCreatedAt)
			}
			if m.IssueDescription != "" {
				fmt.Fprintf(&b, "- **Issue Description**: %s\n", m.IssueDescription)
			}
			if m.IssueURL != "" {
				fmt.Fprintf(&b, "- **Issue URL**: %s\n", m.IssueURL)
			}
			if m.ProjectNamespaceUUID != "" {
				fmt.Fprintf(&b, "- **Cluster UUID**: `%s`\n", m.ProjectNamespaceUUID)
			}
		}
		if report.BundleContext.HasExtractedFiles {
			fmt.Fprintf(&b, "- **Extracted Bundle Dir**: `%s` (podLogs=%v, nodeLogs=%v)\n",
				report.BundleContext.ExtractedDir, report.BundleContext.HasPodLogs, report.BundleContext.HasNodeLogs)
		}
		// Only the count of collected namespaces: the full list repeats on every
		// call and is rarely actionable (JSON bundleContext.collectedNamespaces has it).
		if len(report.BundleContext.CollectedNamespaces) > 0 {
			fmt.Fprintf(&b, "- **Collected Namespaces**: %d\n", len(report.BundleContext.CollectedNamespaces))
		}
		if len(report.BundleContext.UncollectedNamespaces) > 0 {
			fmt.Fprintf(&b, "- **Uncollected Namespaces (%d)**: `%s`\n",
				len(report.BundleContext.UncollectedNamespaces), strings.Join(report.BundleContext.UncollectedNamespaces, "`, `"))
		}
	}

	if md, ok := report.Data.(MarkdownData); ok && md != nil {
		md.WriteMarkdown(&b)
	}

	b.WriteString("\n## Findings\n\n")
	if len(report.Findings) == 0 {
		if report.Status == HealthStatusUnknown {
			b.WriteString("No findings reported, but diagnostic checks were incomplete (see details/warnings).\n")
		} else {
			b.WriteString("No issues detected.\n")
		}
	} else {
		for _, f := range report.Findings {
			res := ""
			if f.Resource != "" {
				res = fmt.Sprintf(" (`%s`)", f.Resource)
			}
			fmt.Fprintf(&b, "- **[%s][%s]** %s%s: %s\n",
				strings.ToUpper(string(f.Severity)), f.Category, f.Title, res, f.Message)
			if f.Suggestion != "" {
				fmt.Fprintf(&b, "  - *Next step*: %s\n", f.Suggestion)
			}
		}
	}

	if len(report.Warnings) > 0 {
		b.WriteString("\n## Collection Warnings\n\n")
		for _, w := range report.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}

	return b.String()
}

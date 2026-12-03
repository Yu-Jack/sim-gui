package overview

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
)

// VersionReport is one version's overview result for a cross-version comparison.
// Err is set (and Report nil) when the overview could not run for that version.
type VersionReport struct {
	VersionID string
	Report    *common.DiagnosticReport
	Err       string
}

var digitsRe = regexp.MustCompile(`[0-9]+`)

// findingKey identifies "the same finding" across versions even when counts in
// its title or resource change (e.g. "10 VMs ..." vs "34 VMs ...").
func findingKey(f common.Finding) string {
	return f.Category + "|" + digitsRe.ReplaceAllString(f.Resource, "#") + "|" + digitsRe.ReplaceAllString(f.Title, "#")
}

func overviewData(r *common.DiagnosticReport) *OverviewData {
	if r == nil {
		return nil
	}
	d, _ := r.Data.(*OverviewData)
	return d
}

// FormatComparisonMarkdown renders overviews of several versions side by side:
// a summary table, finding changes between consecutive versions, and nodes
// whose OS image, kernel, kubelet, or readiness changed.
func FormatComparisonMarkdown(workspace string, versions []VersionReport) string {
	var b strings.Builder
	ids := make([]string, len(versions))
	for i, v := range versions {
		ids[i] = v.VersionID
	}
	fmt.Fprintf(&b, "# Overview Comparison: `%s` (%s)\n\n", workspace, strings.Join(ids, " → "))

	var ok []VersionReport
	for _, v := range versions {
		if v.Report == nil {
			fmt.Fprintf(&b, "- **`%s`**: overview failed: %s\n", v.VersionID, v.Err)
			continue
		}
		ok = append(ok, v)
	}
	if len(ok) == 0 {
		return b.String()
	}

	writeComparisonSummary(&b, ok)
	writeFindingChanges(&b, ok)
	writeNodeChanges(&b, ok)
	return b.String()
}

func writeComparisonSummary(b *strings.Builder, versions []VersionReport) {
	b.WriteString("\n## Summary\n\n| Metric |")
	for _, v := range versions {
		fmt.Fprintf(b, " `%s` |", v.VersionID)
	}
	b.WriteString("\n| --- |")
	for range versions {
		b.WriteString(" --- |")
	}
	b.WriteString("\n")

	row := func(name string, cell func(r *common.DiagnosticReport, d *OverviewData) string) {
		cells := make([]string, len(versions))
		allSame := true
		for i, v := range versions {
			d := overviewData(v.Report)
			if d == nil {
				cells[i] = "-"
			} else {
				cells[i] = common.DefaultString(cell(v.Report, d), "-")
			}
			if cells[i] != cells[0] {
				allSame = false
			}
		}
		// Bold the metric when it changes across versions so drift stands out.
		if !allSame {
			name = "**" + name + "**"
		}
		fmt.Fprintf(b, "| %s | %s |\n", name, strings.Join(cells, " | "))
	}

	row("Bundle created", func(r *common.DiagnosticReport, _ *OverviewData) string {
		if r.BundleContext == nil || r.BundleContext.Metadata == nil {
			return ""
		}
		return r.BundleContext.Metadata.BundleCreatedAt
	})
	row("Status (crit/warn)", func(r *common.DiagnosticReport, _ *OverviewData) string {
		return fmt.Sprintf("%s (%d/%d)", r.Status, r.Counts.Critical, r.Counts.Warning)
	})
	row("Harvester", func(_ *common.DiagnosticReport, d *OverviewData) string { return d.HarvesterVersion })
	row("Kubernetes", func(_ *common.DiagnosticReport, d *OverviewData) string { return d.KubernetesVersion })
	row("Node OS image", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return uniqueNodeValues(d, func(n NodeOverview) string { return n.OSImage })
	})
	row("Node kernel", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return uniqueNodeValues(d, func(n NodeOverview) string { return n.KernelVersion })
	})
	row("Nodes ready", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return fmt.Sprintf("%d/%d (%d cordoned)", d.Summary.NodesReady, d.Summary.NodesTotal, d.Summary.NodesUnschedulable)
	})
	row("Pods unhealthy", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return fmt.Sprintf("%d/%d", d.Summary.PodsUnhealthy, d.Summary.PodsTotal)
	})
	row("Volumes degraded/faulted", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return fmt.Sprintf("%d/%d of %d", d.Summary.VolumesDegraded, d.Summary.VolumesFaulted, d.Summary.VolumesTotal)
	})
	row("VMs running/stopped/abnormal", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return fmt.Sprintf("%d/%d/%d of %d", d.Summary.VMsRunning, d.Summary.VMsStopped, d.Summary.VMsAbnormal, d.Summary.VMsTotal)
	})
	row("VMs stopped but should run", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return fmt.Sprintf("%d", d.Summary.VMsShouldBeRunning)
	})
	row("Default CPU model support", func(_ *common.DiagnosticReport, d *OverviewData) string {
		for _, c := range d.CPUModels {
			if c.IsDefault {
				return fmt.Sprintf("%s %d/%d nodes, %d VMs", c.Model, len(c.SupportedNodes), len(c.SupportedNodes)+len(c.UnsupportedNodes), c.VMs)
			}
		}
		return common.DefaultString(d.KubeVirtCPUModel, "")
	})
	row("Latest upgrade", func(_ *common.DiagnosticReport, d *OverviewData) string {
		if len(d.Upgrades) == 0 {
			return ""
		}
		u := d.Upgrades[0]
		return fmt.Sprintf("%s %s", u.Version, u.State)
	})
	row("Warning events", func(_ *common.DiagnosticReport, d *OverviewData) string {
		return fmt.Sprintf("%d", d.Summary.WarningEventsTotal)
	})
	row("Uncollected ns with PVCs", func(_ *common.DiagnosticReport, d *OverviewData) string {
		var names []string
		for _, u := range d.UncollectedNamespaces {
			if len(u.PVCs) > 0 {
				names = append(names, fmt.Sprintf("%s (%d)", u.Namespace, len(u.PVCs)))
			}
		}
		return strings.Join(names, ", ")
	})
}

func uniqueNodeValues(d *OverviewData, get func(NodeOverview) string) string {
	seen := map[string]int{}
	for _, n := range d.Nodes {
		if v := get(n); v != "" {
			seen[v]++
		}
	}
	vals := make([]string, 0, len(seen))
	for v, n := range seen {
		if len(seen) > 1 {
			v = fmt.Sprintf("%s ×%d", v, n)
		}
		vals = append(vals, v)
	}
	sort.Strings(vals)
	return strings.Join(vals, ", ")
}

func writeFindingChanges(b *strings.Builder, versions []VersionReport) {
	if len(versions) < 2 {
		return
	}
	b.WriteString("\n## Finding Changes\n")
	for i := 1; i < len(versions); i++ {
		prev, cur := versions[i-1], versions[i]
		before := map[string]common.Finding{}
		for _, f := range prev.Report.Findings {
			before[findingKey(f)] = f
		}
		var added, changed []string
		seen := map[string]bool{}
		for _, f := range cur.Report.Findings {
			k := findingKey(f)
			seen[k] = true
			old, existed := before[k]
			switch {
			case !existed:
				added = append(added, fmt.Sprintf("[%s] %s", f.Severity, f.Title))
			case old.Title != f.Title || old.Severity != f.Severity:
				changed = append(changed, fmt.Sprintf("[%s → %s] %s → %s", old.Severity, f.Severity, old.Title, f.Title))
			}
		}
		var resolved []string
		for _, f := range prev.Report.Findings {
			if !seen[findingKey(f)] {
				resolved = append(resolved, fmt.Sprintf("[%s] %s", f.Severity, f.Title))
			}
		}

		fmt.Fprintf(b, "\n### `%s` → `%s`\n\n", prev.VersionID, cur.VersionID)
		if len(added)+len(changed)+len(resolved) == 0 {
			b.WriteString("_No finding changes._\n")
			continue
		}
		writeList(b, "New", added)
		writeList(b, "Changed", changed)
		writeList(b, "Resolved", resolved)
	}
}

func writeList(b *strings.Builder, title string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "- **%s (%d)**\n", title, len(items))
	for _, it := range items {
		fmt.Fprintf(b, "  - %s\n", it)
	}
}

func writeNodeChanges(b *strings.Builder, versions []VersionReport) {
	if len(versions) < 2 {
		return
	}
	describe := func(n NodeOverview) string {
		ready := "Ready"
		if !n.Ready {
			ready = "NotReady"
		}
		if n.Unschedulable {
			ready += ",Cordoned"
		}
		return fmt.Sprintf("%s / %s / %s / %s", ready, common.DefaultString(n.KubeletVersion, "-"),
			common.DefaultString(n.OSImage, "-"), common.DefaultString(n.KernelVersion, "-"))
	}

	perNode := map[string][]string{}
	var names []string
	for i, v := range versions {
		for _, n := range overviewData(v.Report).Nodes {
			if _, ok := perNode[n.Name]; !ok {
				perNode[n.Name] = make([]string, len(versions))
				names = append(names, n.Name)
			}
			perNode[n.Name][i] = describe(n)
		}
	}
	sort.Strings(names)

	var rows []string
	for _, name := range names {
		cells := perNode[name]
		changed := false
		for i := range cells {
			if cells[i] == "" {
				cells[i] = "(absent)"
			}
			if cells[i] != cells[0] {
				changed = true
			}
		}
		if changed {
			rows = append(rows, fmt.Sprintf("| `%s` | %s |", name, strings.Join(cells, " | ")))
		}
	}

	b.WriteString("\n## Node Changes\n\n")
	if len(rows) == 0 {
		b.WriteString("_No node status, kubelet, OS image, or kernel changes._\n")
		return
	}
	b.WriteString("Each cell: status / kubelet / OS image / kernel.\n\n| Node |")
	for _, v := range versions {
		fmt.Fprintf(b, " `%s` |", v.VersionID)
	}
	b.WriteString("\n| --- |")
	for range versions {
		b.WriteString(" --- |")
	}
	b.WriteString("\n" + strings.Join(rows, "\n") + "\n")
}

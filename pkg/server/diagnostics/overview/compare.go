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

// findingKey identifies findings across versions while only normalizing counts
// in aggregate resources; per-resource names remain exact.
func findingKey(f common.Finding) string {
	resource := f.Resource
	switch f.Category {
	case "pod":
		if strings.HasPrefix(resource, "pods (") {
			resource = digitsRe.ReplaceAllString(resource, "#")
		}
	case "storage":
		if strings.HasPrefix(resource, "longhorn-volumes (") {
			resource = digitsRe.ReplaceAllString(resource, "#")
		}
	case "vm":
		if strings.HasPrefix(resource, "virtualmachines (") {
			resource = digitsRe.ReplaceAllString(resource, "#")
		}
	case "event":
		if strings.HasPrefix(resource, "events (") {
			resource = digitsRe.ReplaceAllString(resource, "#")
		}
	case "bundle":
		if strings.HasPrefix(resource, "namespaces (") {
			resource = digitsRe.ReplaceAllString(resource, "#")
		}
	}
	return f.Category + "|" + resource + "|" + digitsRe.ReplaceAllString(f.Title, "#")
}

func overviewData(r *common.DiagnosticReport) *OverviewData {
	if r == nil {
		return nil
	}
	d, _ := r.Data.(*OverviewData)
	return d
}

// FormatComparisonMarkdown renders overviews of several versions side by side:
// a summary table, finding changes between adjacent versions, and node changes.
func FormatComparisonMarkdown(workspace string, versions []VersionReport) string {
	var b strings.Builder
	ids := make([]string, len(versions))
	for i, v := range versions {
		ids[i] = v.VersionID
	}
	fmt.Fprintf(&b, "# Overview Comparison: `%s` (%s)\n\n", workspace, strings.Join(ids, " → "))

	for _, v := range versions {
		if v.Report == nil {
			err := strings.TrimSpace(v.Err)
			if err == "" {
				err = "overview report unavailable"
			}
			fmt.Fprintf(&b, "- **`%s`**: overview failed: %s\n", v.VersionID, err)
		}
	}
	if len(versions) == 0 {
		return b.String()
	}

	writeComparisonSummary(&b, versions)
	writeFindingChanges(&b, versions)
	writeNodeChanges(&b, versions)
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
		fmt.Fprintf(b, "\n### `%s` → `%s`\n\n", prev.VersionID, cur.VersionID)
		if prev.Report == nil || cur.Report == nil {
			var reasons []string
			if prev.Report == nil {
				reasons = append(reasons, overviewFailure(prev))
			}
			if cur.Report == nil {
				reasons = append(reasons, overviewFailure(cur))
			}
			writeList(b, "Cannot compare", []string{strings.Join(reasons, "; ")})
			continue
		}

		before := map[string]common.Finding{}
		for _, f := range prev.Report.Findings {
			before[findingKey(f)] = f
		}
		var added, changed, ongoing, notObserved, cannotCompare, resolved []string
		seen := map[string]bool{}
		for _, f := range cur.Report.Findings {
			k := findingKey(f)
			seen[k] = true
			old, existed := before[k]
			if !existed {
				coverage := assessFindingCoverage(prev.Report, f)
				if coverage.state == coverageComplete {
					added = append(added, describeFinding(f))
				} else {
					cannotCompare = append(cannotCompare, describeFinding(f)+" (previous version: "+coverage.reason+")")
				}
				continue
			}
			if old.Title != f.Title || old.Severity != f.Severity || old.Message != f.Message {
				changed = append(changed, fmt.Sprintf("[%s → %s] %s → %s", old.Severity, f.Severity, old.Title, f.Title))
			} else {
				ongoing = append(ongoing, describeFinding(f))
			}
		}

		for _, f := range prev.Report.Findings {
			if seen[findingKey(f)] {
				continue
			}
			coverage := assessFindingCoverage(cur.Report, f)
			switch coverage.state {
			case coveragePartial:
				notObserved = append(notObserved, describeFinding(f)+" ("+coverage.reason+")")
			case coverageComplete:
				if confirmsFindingResolved(f, cur.Report) {
					resolved = append(resolved, describeFinding(f))
				} else {
					notObserved = append(notObserved, describeFinding(f)+" (no affirmative recovery evidence in the newer overview)")
				}
			default:
				cannotCompare = append(cannotCompare, describeFinding(f)+" ("+coverage.reason+")")
			}
		}

		if len(added)+len(changed)+len(ongoing)+len(notObserved)+len(cannotCompare)+len(resolved) == 0 {
			b.WriteString("_No finding changes._\n")
			continue
		}
		writeList(b, "New", added)
		writeList(b, "Changed", changed)
		writeList(b, "Ongoing", ongoing)
		writeList(b, "Not observed in newer version", notObserved)
		writeList(b, "Cannot compare", cannotCompare)
		writeList(b, "Confirmed resolved", resolved)
	}
}

func overviewFailure(version VersionReport) string {
	err := strings.TrimSpace(version.Err)
	if err == "" {
		err = "overview report unavailable"
	}
	return fmt.Sprintf("`%s`: %s", version.VersionID, err)
}

func describeFinding(f common.Finding) string {
	return fmt.Sprintf("[%s] %s", f.Severity, f.Title)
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
		data := overviewData(v.Report)
		if data == nil {
			continue
		}
		for _, n := range data.Nodes {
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
		for i, version := range versions {
			if version.Report == nil || overviewData(version.Report) == nil {
				cells[i] = "unavailable"
			} else if cells[i] == "" {
				cells[i] = "(absent)"
			}
		}
		changed := false
		for i := 1; i < len(versions); i++ {
			if versions[i-1].Report == nil || versions[i].Report == nil ||
				overviewData(versions[i-1].Report) == nil || overviewData(versions[i].Report) == nil {
				continue
			}
			if cells[i] != cells[i-1] {
				changed = true
			}
		}
		if changed {
			rows = append(rows, fmt.Sprintf("| `%s` | %s |", name, strings.Join(cells, " | ")))
		}
	}

	b.WriteString("\n## Node Changes\n\n")
	if len(rows) == 0 {
		b.WriteString("_No node changes observed between adjacent versions with successful overviews._\n")
		return
	}
	b.WriteString("Each cell: status / kubelet / OS image / kernel. `unavailable` means that version could not be compared.\n\n| Node |")
	for _, v := range versions {
		fmt.Fprintf(b, " `%s` |", v.VersionID)
	}
	b.WriteString("\n| --- |")
	for range versions {
		b.WriteString(" --- |")
	}
	b.WriteString("\n" + strings.Join(rows, "\n") + "\n")
}

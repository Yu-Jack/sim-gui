package mcp

import (
	"fmt"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"gopkg.in/yaml.v3"
)

func extractCleanYAMLSection(rawYAML, section string) string {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(rawYAML), &doc); err != nil || doc == nil {
		return rawYAML
	}

	if section == "spec" {
		spec, ok := doc["spec"]
		if !ok {
			return "# (no spec field)\n"
		}
		out, err := yaml.Marshal(spec)
		if err != nil {
			return rawYAML
		}
		return string(out)
	}

	if section == "status" {
		status, ok := doc["status"]
		if !ok {
			return "# (no status field)\n"
		}
		out, err := yaml.Marshal(status)
		if err != nil {
			return rawYAML
		}
		return string(out)
	}

	// Default "all": strip noisy Kubernetes metadata fields
	if meta, ok := doc["metadata"].(map[string]any); ok {
		delete(meta, "managedFields")
		delete(meta, "resourceVersion")
		delete(meta, "uid")
		delete(meta, "generation")
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return rawYAML
	}
	return string(out)
}

func formatResourceHistoryMarkdown(workspace, resourceRef, section string, diffOnly bool, results []service.ResourceVersionResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Resource History: `%s`\n\n", resourceRef)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Section**: `%s` | **DiffOnly**: `%v`\n\n", workspace, section, diffOnly)

	cleaned := make([]string, len(results))
	for i, r := range results {
		if r.Status == "found" {
			cleaned[i] = extractCleanYAMLSection(r.Content, section)
		}
	}

	// Quick cross-version change summary
	b.WriteString("## Version Comparison Summary\n\n")
	var prevVer, prevContent string
	type versionDiff struct {
		fromVer string
		toVer   string
		diff    string
	}
	var diffs []versionDiff

	for i, r := range results {
		if r.Status != "found" {
			fmt.Fprintf(&b, "- **`%s`**: %s (%s)\n", r.VersionID, r.Status, strings.TrimSpace(r.Error))
			continue
		}
		if prevVer == "" {
			fmt.Fprintf(&b, "- **`%s`**: found (baseline)\n", r.VersionID)
		} else if cleaned[i] == prevContent {
			fmt.Fprintf(&b, "- **`%s`**: identical to `%s`\n", r.VersionID, prevVer)
		} else {
			fmt.Fprintf(&b, "- **`%s`**: **CHANGED** compared to `%s`\n", r.VersionID, prevVer)
			diffs = append(diffs, versionDiff{
				fromVer: prevVer,
				toVer:   r.VersionID,
				diff:    computeLineDiff(prevContent, cleaned[i]),
			})
		}
		prevVer = r.VersionID
		prevContent = cleaned[i]
	}

	// Always include compact unified diffs between consecutive changed versions
	if len(diffs) > 0 {
		b.WriteString("\n## Diffs Between Versions\n")
		for _, d := range diffs {
			fmt.Fprintf(&b, "\n### `%s` → `%s`\n\n```diff\n%s```\n", d.fromVer, d.toVer, d.diff)
		}
	}

	if diffOnly {
		return b.String()
	}

	// Emit YAML per version, deduplicating identical consecutive versions to save tokens
	prevVer = ""
	prevContent = ""
	for i, r := range results {
		if r.Status != "found" {
			continue
		}
		if prevVer != "" && cleaned[i] == prevContent {
			fmt.Fprintf(&b, "\n## Version `%s`\n\n*(Identical to `%s`)*\n", r.VersionID, prevVer)
			continue
		}
		fmt.Fprintf(&b, "\n## Version `%s` (`%s`)\n\n```yaml\n%s```\n", r.VersionID, section, cleaned[i])
		prevVer = r.VersionID
		prevContent = cleaned[i]
	}

	return b.String()
}

// computeLineDiff produces a concise unified-style line diff with 2 lines of context using LCS.
func computeLineDiff(oldText, newText string) string {
	a := strings.Split(strings.TrimRight(oldText, "\n"), "\n")
	b := strings.Split(strings.TrimRight(newText, "\n"), "\n")
	m, n := len(a), len(b)

	// Guard against huge inputs
	if m*n > 4_000_000 {
		return fmt.Sprintf("(diff skipped: input too large (%d vs %d lines); inspect full YAML)\n", m, n)
	}

	dp := make([][]int, m+1)
	for i := range dp {
		dp[i] = make([]int, n+1)
	}
	for i := m - 1; i >= 0; i-- {
		for j := n - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	type op struct {
		kind byte // ' ', '-', '+'
		line string
	}
	var ops []op
	i, j := 0, 0
	for i < m && j < n {
		if a[i] == b[j] {
			ops = append(ops, op{' ', a[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, op{'-', a[i]})
			i++
		} else {
			ops = append(ops, op{'+', b[j]})
			j++
		}
	}
	for ; i < m; i++ {
		ops = append(ops, op{'-', a[i]})
	}
	for ; j < n; j++ {
		ops = append(ops, op{'+', b[j]})
	}

	const ctxLines = 2
	include := make([]bool, len(ops))
	for idx, o := range ops {
		if o.kind != ' ' {
			start := idx - ctxLines
			if start < 0 {
				start = 0
			}
			end := idx + ctxLines
			if end >= len(ops) {
				end = len(ops) - 1
			}
			for k := start; k <= end; k++ {
				include[k] = true
			}
		}
	}

	var out strings.Builder
	skipping := false
	for idx, o := range ops {
		if !include[idx] {
			if !skipping && out.Len() > 0 {
				out.WriteString("...\n")
				skipping = true
			}
			continue
		}
		skipping = false
		fmt.Fprintf(&out, "%c %s\n", o.kind, o.line)
	}
	return out.String()
}

func formatLiveMigrationMarkdown(workspace, versionID, namespace string, res service.LiveMigrationCheckResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Live Migration Compatibility: `%s/%s`\n\n", namespace, res.PodName)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Version**: `%s`\n", workspace, versionID)
	writeLiveMigrationBody(&b, "##", res)
	return b.String()
}

func formatVMLiveMigrationMarkdown(workspace, versionID, namespace string, vm service.VirtualMachinePodsResult, results []service.LiveMigrationCheckResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Live Migration Check: VM `%s/%s`\n\n", namespace, vm.VMName)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Version**: `%s`\n", workspace, versionID)
	fmt.Fprintf(&b, "- **Pods**: %d (newest first) | **VMIM**: %d\n\n", len(vm.Pods), len(vm.Migrations))

	if len(vm.Migrations) > 0 {
		b.WriteString("## VMIM History\n\n")
		b.WriteString("| VMIM | Created | Source Pod | Target Pod |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, m := range vm.Migrations {
			fmt.Fprintf(&b, "| `%s` | %s | `%s` | `%s` |\n", m.Name, m.CreationTime, m.SourcePod, m.TargetPod)
		}
		b.WriteString("\n")
	}

	if len(results) == 0 {
		b.WriteString("No virt-launcher pods found for this VM.\n")
		return b.String()
	}

	for i, res := range results {
		created := ""
		if i < len(vm.Pods) {
			created = vm.Pods[i].CreationTime
		}
		fmt.Fprintf(&b, "## Pod `%s` (created %s)\n\n", res.PodName, created)
		if res.Error != "" {
			fmt.Fprintf(&b, "Check failed: %s\n\n", res.Error)
			continue
		}
		writeLiveMigrationBody(&b, "###", res)
		b.WriteString("\n")
	}
	return b.String()
}

func writeLiveMigrationBody(b *strings.Builder, heading string, res service.LiveMigrationCheckResult) {
	affinityTerms := 0
	if res.NodeAffinity != nil {
		affinityTerms = len(res.NodeAffinity.NodeSelectorTerms)
	}
	fmt.Fprintf(b, "- **Pod NodeSelector Labels**: %d | **Required NodeAffinity Terms**: %d\n", len(res.NodeSelector), affinityTerms)
	if blocking := res.BlockingOnAllNodes; len(blocking) > 0 {
		parts := make([]string, 0, len(blocking))
		for _, m := range blocking {
			parts = append(parts, "`"+m.String()+"`")
		}
		fmt.Fprintf(b, "- **Blocking on every node**: %s\n", strings.Join(parts, ", "))
	}
	b.WriteString("\n")

	fmt.Fprintf(b, "%s Node Compatibility (nodeSelector, required affinity, taints, cordon)\n\n", heading)
	b.WriteString("| Node | Compatible | Unsatisfied Constraints | Ignored Taints |\n")
	b.WriteString("| --- | --- | --- | --- |\n")
	for _, nr := range res.NodeResults {
		missingStr := "None"
		if len(nr.Mismatches) > 0 {
			parts := make([]string, 0, len(nr.Mismatches))
			for _, m := range nr.Mismatches {
				parts = append(parts, "`"+m.String()+"`")
			}
			missingStr = strings.Join(parts, ", ")
		}
		status := "Yes"
		if !nr.Fits {
			status = "**No**"
		}
		ignored := "-"
		if len(nr.IgnoredTaints) > 0 {
			ignored = "`" + strings.Join(nr.IgnoredTaints, "`, `") + "` (node Ready)"
		}
		fmt.Fprintf(b, "| `%s` | %s | %s | %s |\n", nr.NodeName, status, missingStr, ignored)
	}

	if len(res.NodeToNodeCompatibilities) > 0 {
		fmt.Fprintf(b, "\n%s Node-to-Node KubeVirt Label Gaps\n\n", heading)
		for _, n2n := range res.NodeToNodeCompatibilities {
			parts := make([]string, 0, len(n2n.MissingLabels))
			for _, ml := range n2n.MissingLabels {
				parts = append(parts, fmt.Sprintf("`%s=%s`", ml.Key, ml.Value))
			}
			fmt.Fprintf(b, "- **`%s` → `%s`**: target missing %d label(s): %s\n",
				n2n.SourceNode, n2n.TargetNode, len(n2n.MissingLabels), strings.Join(parts, ", "))
		}
	}
}

// formatResourceLabelHistoryMarkdown renders only the label changes matching
// prefixes between consecutive found versions, so large label sets (hundreds of
// node cpu-model / cpu-feature labels) are compared without dumping YAML.
func formatResourceLabelHistoryMarkdown(workspace, resourceRef string, prefixes []string, results []service.ResourceVersionResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Resource Label History: `%s`\n\n", resourceRef)
	fmt.Fprintf(&b, "- **Workspace**: `%s` | **Label prefixes**: `%s`\n\n", workspace, strings.Join(prefixes, "`, `"))

	b.WriteString("## Versions\n\n")
	type pair struct {
		from, to string
		diff     service.LabelDiff
	}
	var pairs []pair
	var prevVer string
	var prevLabels map[string]string
	for _, r := range results {
		if r.Status != "found" || r.Labels == nil {
			fmt.Fprintf(&b, "- **`%s`**: %s (%s)\n", r.VersionID, r.Status, strings.TrimSpace(r.Error))
			continue
		}
		matching := 0
		for k := range r.Labels {
			if service.MatchesLabelPrefix(k, prefixes) {
				matching++
			}
		}
		switch {
		case prevVer == "":
			fmt.Fprintf(&b, "- **`%s`**: %d matching labels (baseline)\n", r.VersionID, matching)
		default:
			d := service.DiffLabels(prevLabels, r.Labels, prefixes)
			if d.Empty() {
				fmt.Fprintf(&b, "- **`%s`**: %d matching labels, identical to `%s`\n", r.VersionID, matching, prevVer)
			} else {
				fmt.Fprintf(&b, "- **`%s`**: %d matching labels, **CHANGED** vs `%s` (+%d added, -%d removed, ~%d changed)\n",
					r.VersionID, matching, prevVer, len(d.Added), len(d.Removed), len(d.Changed))
				pairs = append(pairs, pair{from: prevVer, to: r.VersionID, diff: d})
			}
		}
		prevVer = r.VersionID
		prevLabels = r.Labels
	}

	for _, p := range pairs {
		fmt.Fprintf(&b, "\n## `%s` → `%s`\n", p.from, p.to)
		for _, prefix := range prefixes {
			writeLabelDiffForPrefix(&b, prefix, p.diff)
		}
	}
	return b.String()
}

// writeLabelDiffForPrefix prints one prefix's changes with the prefix stripped
// from keys; values are omitted when they are the common "true".
func writeLabelDiffForPrefix(b *strings.Builder, prefix string, d service.LabelDiff) {
	entry := func(e service.LabelEntry) string {
		k := strings.TrimPrefix(e.Key, prefix)
		if e.Value == "true" {
			return "`" + k + "`"
		}
		return fmt.Sprintf("`%s=%s`", k, e.Value)
	}
	var removed, added, changed []string
	for _, e := range d.Removed {
		if strings.HasPrefix(e.Key, prefix) {
			removed = append(removed, entry(e))
		}
	}
	for _, e := range d.Added {
		if strings.HasPrefix(e.Key, prefix) {
			added = append(added, entry(e))
		}
	}
	for _, c := range d.Changed {
		if strings.HasPrefix(c.Key, prefix) {
			changed = append(changed, fmt.Sprintf("`%s`: `%s` → `%s`", strings.TrimPrefix(c.Key, prefix), c.Old, c.New))
		}
	}
	if len(removed)+len(added)+len(changed) == 0 {
		return
	}
	fmt.Fprintf(b, "\n**`%s`**\n\n", prefix)
	if len(removed) > 0 {
		fmt.Fprintf(b, "- Removed (%d): %s\n", len(removed), strings.Join(removed, ", "))
	}
	if len(added) > 0 {
		fmt.Fprintf(b, "- Added (%d): %s\n", len(added), strings.Join(added, ", "))
	}
	if len(changed) > 0 {
		fmt.Fprintf(b, "- Changed (%d): %s\n", len(changed), strings.Join(changed, "; "))
	}
}

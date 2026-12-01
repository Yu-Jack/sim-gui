package logs

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"strings"
)

func (l *LogScannerData) WriteMarkdown(b *strings.Builder) {
	b.WriteString("\n## Raw Bundle Log Scan\n\n")
	fmt.Fprintf(b, "- **Scope**: `%s` | **Query**: `%s` | **Files Scanned**: %d | **Matches**: %d in %d files\n",
		l.Scope, common.DefaultString(l.Query, "<default error signatures>"), l.Summary.FilesScanned, l.Summary.TotalMatches, l.Summary.FilesMatched)
	var filters []string
	if l.NodeFilter != "" {
		filters = append(filters, fmt.Sprintf("node=`%s`", l.NodeFilter))
	}
	if l.NamespaceFilter != "" {
		filters = append(filters, fmt.Sprintf("namespace=`%s`", l.NamespaceFilter))
	}
	if l.PodFilter != "" {
		filters = append(filters, fmt.Sprintf("pod=`%s`", l.PodFilter))
	}
	if len(filters) > 0 {
		fmt.Fprintf(b, "- **Filters**: %s\n", strings.Join(filters, ", "))
	}

	for _, m := range l.Matches {
		fmt.Fprintf(b, "\n### `%s` (%d matches)\n\n```text\n", m.RelativePath, m.TotalMatches)
		for _, line := range m.Lines {
			fmt.Fprintf(b, "L%d: %s\n", line.LineNumber, line.Text)
		}
		b.WriteString("```\n")
	}
}

// FormatLogContentMarkdown renders a LogContentResult into Markdown for MCP and REST ?format=markdown.
func FormatLogContentMarkdown(workspace, versionID string, res *LogContentResult) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Log Content: `%s` (%s / %s)\n\n", res.Path, workspace, versionID)
	if res.StartLine > 0 && res.EndLine > 0 {
		if res.TotalLines > 0 {
			fmt.Fprintf(&b, "- **Mode**: `%s` | **Lines**: %d–%d of %d\n\n", res.Mode, res.StartLine, res.EndLine, res.TotalLines)
		} else {
			fmt.Fprintf(&b, "- **Mode**: `%s` | **Lines**: %d–%d\n\n", res.Mode, res.StartLine, res.EndLine)
		}
	} else {
		fmt.Fprintf(&b, "- **Mode**: `%s`\n\n", res.Mode)
	}
	fmt.Fprintf(&b, "```text\n%s\n```\n", strings.TrimRight(res.Content, "\n"))
	return b.String()
}

package logs

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

// RunLogScanner scans extracted support bundle node logs (kernel, kubelet, rke2-server, containerd)
// and optionally pod logs for error signatures or a custom keyword query.
// Prefers scanning inside the running code-server container (where Node Explorer extracts bundles),
// falling back to local extracted files when available.
func RunLogScanner(version model.Version, workspaceName string, opts LogScanOptions) (*common.DiagnosticReport, error) {
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		return nil, fmt.Errorf("query parameter is required")
	}

	report := common.NewReport("logs", workspaceName, version)

	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope != "nodes" && scope != "pods" && scope != "all" {
		scope = "all"
	}

	maxPerFile := opts.MaxPerFile
	if maxPerFile <= 0 {
		maxPerFile = defaultMaxLinesPerFile
	}
	if maxPerFile > maxLinesPerFileLimit {
		maxPerFile = maxLinesPerFileLimit
	}

	data := &LogScannerData{
		Scope:           scope,
		Query:           query,
		NodeFilter:      strings.TrimSpace(opts.Node),
		NamespaceFilter: strings.TrimSpace(opts.Namespace),
		PodFilter:       strings.TrimSpace(opts.Pod),
		AvailableNodes:  []string{},
		Matches:         []LogFileMatch{},
	}

	maxLineLen := opts.MaxLineLength
	if maxLineLen < 0 {
		maxLineLen = 0
	}

	// Priority 1: Scan inside the code-server container where Node Explorer extracts files
	if opts.ContainerExec != nil && opts.ContainerBaseDir != "" {
		if ok, err := scanLogsInContainer(opts.ContainerExec, opts.ContainerBaseDir, data, maxPerFile, maxLineLen); err == nil && ok {
			data.Extracted = true
			data.ScanSource = "code-server"
			return finalizeLogReport(report, data), nil
		}
	}

	// Priority 2: Fallback to locally extracted support bundle directory
	if report.BundleContext == nil || !report.BundleContext.HasExtractedFiles || report.BundleContext.ExtractedDir == "" {
		report.Findings = append(report.Findings, common.Finding{
			Severity:   common.SeverityInfo,
			Category:   "logs",
			Title:      "Support bundle is not yet extracted",
			Message:    "Raw node/pod log scanning reads extracted bundle files from the Node Explorer container (or local extracted directory).",
			Suggestion: "Open the Node Explorer tab once for this version so sim-gui extracts the bundle (including nodes/*.zip) into code-server, then re-run Log Scanner.",
		})
		report.Counts = common.CountFindings(report.Findings)
		report.Status = common.HealthStatusUnknown
		report.Data = data
		report.Summary = "Support bundle is not extracted yet; open Node Explorer first."
		return report, nil
	}

	data.Extracted = true
	data.ScanSource = "local"
	root := report.BundleContext.ExtractedDir

	// Discover available nodes under nodes/
	nodesDir := filepath.Join(root, "nodes")
	if entries, err := os.ReadDir(nodesDir); err == nil {
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				data.AvailableNodes = append(data.AvailableNodes, e.Name())
			}
		}
		sort.Strings(data.AvailableNodes)
	}

	type targetFile struct {
		source          string
		nodeOrNamespace string
		fileName        string
		absPath         string
		relPath         string
	}
	var targets []targetFile

	// 1. Collect node log files
	if scope == "nodes" || scope == "all" {
		priorityLogs := []string{"kernel.log", "kubelet.log", "rke2-server.log", "rke2-agent.log", "containerd.log"}
		for _, nodeName := range data.AvailableNodes {
			if data.NodeFilter != "" && nodeName != data.NodeFilter {
				continue
			}
			logDir := filepath.Join(nodesDir, nodeName, "logs")
			seen := map[string]bool{}
			for _, name := range priorityLogs {
				abs := filepath.Join(logDir, name)
				if info, err := os.Stat(abs); err == nil && !info.IsDir() {
					seen[name] = true
					targets = append(targets, targetFile{
						source:          "node",
						nodeOrNamespace: nodeName,
						fileName:        name,
						absPath:         abs,
						relPath:         filepath.Join("nodes", nodeName, "logs", name),
					})
				}
			}
			// Also include other .log and rotated .log.<N> files in nodes/<node>/logs/
			if entries, err := os.ReadDir(logDir); err == nil {
				for _, e := range entries {
					if e.IsDir() || seen[e.Name()] || !isLogFileName(e.Name()) {
						continue
					}
					targets = append(targets, targetFile{
						source:          "node",
						nodeOrNamespace: nodeName,
						fileName:        e.Name(),
						absPath:         filepath.Join(logDir, e.Name()),
						relPath:         filepath.Join("nodes", nodeName, "logs", e.Name()),
					})
				}
			}
		}
	}

	// 2. Collect pod log files
	const maxScanWarnings = 20
	addScanWarning := func(msg string) {
		if len(report.Warnings) < maxScanWarnings {
			report.Warnings = append(report.Warnings, msg)
		}
	}
	if scope == "pods" || scope == "all" {
		podLogsRoot := filepath.Join(root, "logs")
		podFilterLower := strings.ToLower(data.PodFilter)
		if _, statErr := os.Stat(podLogsRoot); statErr == nil {
			if walkErr := filepath.WalkDir(podLogsRoot, func(path string, d os.DirEntry, err error) error {
				if err != nil {
					addScanWarning(fmt.Sprintf("walk %s: %v", path, err))
					return nil
				}
				if d.IsDir() {
					return nil
				}
				if !strings.HasSuffix(d.Name(), ".log") {
					return nil
				}
				rel, relErr := filepath.Rel(root, path)
				if relErr != nil {
					return nil
				}
				relSlash := filepath.ToSlash(rel)
				parts := strings.Split(relSlash, "/")
				ns := ""
				if len(parts) >= 2 {
					ns = parts[1]
				}
				if data.NamespaceFilter != "" && ns != data.NamespaceFilter {
					return nil
				}
				if podFilterLower != "" && !strings.Contains(strings.ToLower(relSlash), podFilterLower) {
					return nil
				}
				targets = append(targets, targetFile{
					source:          "pod",
					nodeOrNamespace: ns,
					fileName:        d.Name(),
					absPath:         path,
					relPath:         relSlash,
				})
				return nil
			}); walkErr != nil {
				addScanWarning(fmt.Sprintf("walk pod logs: %v", walkErr))
			}
		} else if !os.IsNotExist(statErr) {
			addScanWarning(fmt.Sprintf("stat pod logs: %v", statErr))
		}
	}

	queryLower := strings.ToLower(data.Query)
	for _, tf := range targets {
		data.Summary.FilesScanned++
		total, lines, scanErr := scanLogFile(tf.absPath, queryLower, maxPerFile, maxLineLen)
		if scanErr != nil {
			addScanWarning(fmt.Sprintf("scan %s: %v", tf.relPath, scanErr))
		}
		if total > 0 {
			data.Summary.FilesMatched++
			data.Summary.TotalMatches += total
			if len(data.Matches) < maxMatchedFiles {
				data.Matches = append(data.Matches, LogFileMatch{
					Source:          tf.source,
					NodeOrNamespace: tf.nodeOrNamespace,
					FileName:        tf.fileName,
					RelativePath:    tf.relPath,
					TotalMatches:    total,
					Lines:           lines,
				})
			}
		}
	}

	return finalizeLogReport(report, data), nil
}

func finalizeLogReport(report *common.DiagnosticReport, data *LogScannerData) *common.DiagnosticReport {
	sort.Slice(data.Matches, func(i, j int) bool {
		if data.Matches[i].Source != data.Matches[j].Source {
			return data.Matches[i].Source < data.Matches[j].Source
		}
		if data.Matches[i].TotalMatches != data.Matches[j].TotalMatches {
			return data.Matches[i].TotalMatches > data.Matches[j].TotalMatches
		}
		return data.Matches[i].RelativePath < data.Matches[j].RelativePath
	})

	if data.Summary.TotalMatches > 0 {
		sev := common.SeverityInfo
		if data.Query == "" {
			sev = common.SeverityWarning
		}
		report.Findings = append(report.Findings, common.Finding{
			Severity:   sev,
			Category:   "logs",
			Resource:   fmt.Sprintf("%d files matched", data.Summary.FilesMatched),
			Title:      fmt.Sprintf("Found %d matching log lines across %d files", data.Summary.TotalMatches, data.Summary.FilesMatched),
			Message:    fmt.Sprintf("Top match: %s (%d lines)", data.Matches[0].RelativePath, data.Matches[0].TotalMatches),
			Suggestion: "Open the matched file in Node Explorer or narrow the search using a specific keyword or node.",
		})
	}

	common.FinalizeReport(report, data, fmt.Sprintf(
		"Scanned %d log files (source=%s, scope=%s): %d matches in %d files.",
		data.Summary.FilesScanned, common.DefaultString(data.ScanSource, "local"), data.Scope, data.Summary.TotalMatches, data.Summary.FilesMatched,
	))
	return report
}

const containerLogScanScript = `
BASE="$1"
SCOPE="$2"
NODE_FILTER="$3"
NS_FILTER="$4"
POD_FILTER="$5"
QUERY="$6"
MAX_LINES="$7"
DEFAULT_PAT="$8"
MAX_FILES="$9"
NOT_FOUND_MARKER="NOT_FOUND"
` + shellFindBundleRoot + `
echo "ROOT:$ROOT"

if [ -d "$ROOT/nodes" ]; then
  for nd in "$ROOT/nodes"/*; do
    if [ -d "$nd" ]; then
      echo "NODE:$(basename "$nd")"
    fi
  done
fi

SCANNED=0
MATCHED_FILES=0

scan_file() {
  SRC="$1"
  OWNER="$2"
  FPATH="$3"
  REL="$4"
  SCANNED=$((SCANNED + 1))

  TMPF=$(mktemp)
  if [ -n "$QUERY" ]; then
    grep -a -n -i -F -- "$QUERY" "$FPATH" > "$TMPF" 2>/dev/null || true
  else
    grep -a -n -i -E -- "$DEFAULT_PAT" "$FPATH" > "$TMPF" 2>/dev/null || true
  fi

  CNT=$(wc -l < "$TMPF" | tr -d ' ')
  case "$CNT" in
    ''|*[!0-9]*) CNT=0 ;;
  esac

  if [ "$CNT" -gt 0 ]; then
    MATCHED_FILES=$((MATCHED_FILES + 1))
    if [ "$MATCHED_FILES" -le "$MAX_FILES" ]; then
      echo "FILE:$SRC|$OWNER|$REL|$CNT"
      tail -n "$MAX_LINES" "$TMPF" | sed 's/^/LINE:/'
    fi
  fi
  rm -f "$TMPF"
}

if [ "$SCOPE" = "nodes" ] || [ "$SCOPE" = "all" ]; then
  if [ -d "$ROOT/nodes" ]; then
    for nd in "$ROOT/nodes"/*; do
      [ -d "$nd" ] || continue
      NNAME=$(basename "$nd")
      if [ -n "$NODE_FILTER" ] && [ "$NNAME" != "$NODE_FILTER" ]; then
        continue
      fi
      LDIR="$nd/logs"
      [ -d "$LDIR" ] || continue
      for f in "$LDIR"/*.log "$LDIR"/*.log.[0-9]*; do
        [ -f "$f" ] || continue
        FNAME=$(basename "$f")
        scan_file "node" "$NNAME" "$f" "nodes/$NNAME/logs/$FNAME"
      done
    done
  fi
fi

if [ "$SCOPE" = "pods" ] || [ "$SCOPE" = "all" ]; then
  if [ -d "$ROOT/logs" ]; then
    POD_SEARCH_DIR="$ROOT/logs"
    if [ -n "$NS_FILTER" ]; then
      POD_SEARCH_DIR="$ROOT/logs/$NS_FILTER"
    fi
    if [ -d "$POD_SEARCH_DIR" ]; then
      POD_FILTER_LOWER=$(printf '%s' "$POD_FILTER" | tr '[:upper:]' '[:lower:]')
      POD_LIST=$(mktemp)
      find "$POD_SEARCH_DIR" -type f -name '*.log' 2>/dev/null | sort > "$POD_LIST"
      while IFS= read -r f; do
        [ -n "$f" ] || continue
        REL="${f#$ROOT/}"
        if [ -n "$POD_FILTER_LOWER" ]; then
          REL_LOWER=$(printf '%s' "$REL" | tr '[:upper:]' '[:lower:]')
          case "$REL_LOWER" in
            *"$POD_FILTER_LOWER"*) ;;
            *) continue ;;
          esac
        fi
        NS=$(echo "$REL" | cut -d'/' -f2)
        scan_file "pod" "$NS" "$f" "$REL"
      done < "$POD_LIST"
      rm -f "$POD_LIST"
    fi
  fi
fi

echo "SCANNED:$SCANNED"
`

func scanLogsInContainer(exec executor.Executor, containerBaseDir string, data *LogScannerData, maxPerFile, maxLineLen int) (bool, error) {
	stdout, _, err := exec.Exec([]string{
		"sh", "-c", containerLogScanScript, "_",
		containerBaseDir,
		data.Scope,
		data.NodeFilter,
		data.NamespaceFilter,
		data.PodFilter,
		data.Query,
		strconv.Itoa(maxPerFile),
		defaultErrorGrepPattern,
		strconv.Itoa(maxMatchedFiles),
	}, nil)
	if err != nil && strings.TrimSpace(stdout) == "" {
		return false, err
	}

	if strings.HasPrefix(strings.TrimSpace(stdout), "NOT_FOUND") {
		return false, nil
	}

	var currentMatch *LogFileMatch
	scanner := bufio.NewScanner(strings.NewReader(stdout))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	foundRoot := false
	for scanner.Scan() {
		line := scanner.Text()
		switch {
		case strings.HasPrefix(line, "ROOT:"):
			foundRoot = true
		case strings.HasPrefix(line, "NODE:"):
			node := strings.TrimSpace(strings.TrimPrefix(line, "NODE:"))
			if node != "" {
				data.AvailableNodes = append(data.AvailableNodes, node)
			}
		case strings.HasPrefix(line, "SCANNED:"):
			if n, convErr := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "SCANNED:"))); convErr == nil {
				if n > data.Summary.FilesScanned {
					data.Summary.FilesScanned = n
				}
			}
		case strings.HasPrefix(line, "FILE:"):
			if currentMatch != nil {
				data.Matches = append(data.Matches, *currentMatch)
			}
			parts := strings.SplitN(strings.TrimPrefix(line, "FILE:"), "|", 4)
			if len(parts) == 4 {
				total, _ := strconv.Atoi(parts[3])
				data.Summary.FilesMatched++
				data.Summary.TotalMatches += total
				currentMatch = &LogFileMatch{
					Source:          parts[0],
					NodeOrNamespace: parts[1],
					FileName:        filepath.Base(parts[2]),
					RelativePath:    parts[2],
					TotalMatches:    total,
					Lines:           []LogLineMatch{},
				}
			} else {
				currentMatch = nil
			}
		case strings.HasPrefix(line, "LINE:") && currentMatch != nil:
			raw := strings.TrimPrefix(line, "LINE:")
			colonIdx := strings.IndexByte(raw, ':')
			if colonIdx > 0 {
				ln, _ := strconv.Atoi(raw[:colonIdx])
				txt := truncateLogLine(raw[colonIdx+1:], maxLineLen)
				currentMatch.Lines = append(currentMatch.Lines, LogLineMatch{
					LineNumber: ln,
					Text:       txt,
				})
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return foundRoot, fmt.Errorf("code-server log scan output truncated: %w", err)
	}
	if currentMatch != nil {
		data.Matches = append(data.Matches, *currentMatch)
	}
	if data.Summary.FilesScanned < data.Summary.FilesMatched {
		data.Summary.FilesScanned = data.Summary.FilesMatched
	}
	sort.Strings(data.AvailableNodes)
	return foundRoot, nil
}

func truncateLogLine(line string, maxLen int) string {
	if maxLen <= 0 || len(line) <= maxLen {
		return line
	}
	return line[:maxLen] + "..."
}

func isLogFileName(name string) bool {
	if strings.HasSuffix(name, ".log") {
		return true
	}
	if idx := strings.LastIndex(name, ".log."); idx > 0 {
		suffix := name[idx+len(".log."):]
		if suffix != "" {
			allDigits := true
			for _, r := range suffix {
				if r < '0' || r > '9' {
					allDigits = false
					break
				}
			}
			return allDigits
		}
	}
	return false
}

// scanLogFile scans a single log file and keeps the LAST maxPerFile matching lines (most recent errors).
func scanLogFile(path, queryLower string, maxPerFile, maxLineLen int) (int, []LogLineMatch, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	total := 0
	lineNum := 0
	ring := make([]LogLineMatch, 0, maxPerFile)

	for scanner.Scan() {
		lineNum++
		text := scanner.Text()
		lower := strings.ToLower(text)
		matched := false
		if queryLower != "" {
			matched = strings.Contains(lower, queryLower)
		} else {
			for _, tok := range defaultErrorTokens {
				if strings.Contains(lower, tok) {
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}
		total++
		entry := LogLineMatch{LineNumber: lineNum, Text: truncateLogLine(text, maxLineLen)}
		if len(ring) < maxPerFile {
			ring = append(ring, entry)
		} else {
			copy(ring, ring[1:])
			ring[maxPerFile-1] = entry
		}
	}

	return total, ring, scanner.Err()
}

package diagnostics

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

const (
	defaultMaxLinesPerFile = 15
	maxLinesPerFileLimit   = 50
	maxMatchedFiles        = 40
	maxLineLength          = 400
)

var defaultErrorTokens = []string{
	"error",
	"fatal",
	"panic",
	"oom",
	"killed process",
	"pleg is not healthy",
	"i/o error",
	"call trace",
	"segfault",
	"timed out",
}

type LogLineMatch struct {
	LineNumber int    `json:"lineNumber"`
	Text       string `json:"text"`
}

type LogFileMatch struct {
	Source          string         `json:"source"` // node | pod
	NodeOrNamespace string         `json:"nodeOrNamespace"`
	FileName        string         `json:"fileName"`
	RelativePath    string         `json:"relativePath"`
	TotalMatches    int            `json:"totalMatches"`
	Lines           []LogLineMatch `json:"lines"`
}

type LogScanSummary struct {
	FilesScanned int `json:"filesScanned"`
	FilesMatched int `json:"filesMatched"`
	TotalMatches int `json:"totalMatches"`
}

type LogScannerData struct {
	Extracted      bool           `json:"extracted"`
	ScanSource     string         `json:"scanSource,omitempty"` // code-server | local
	Scope          string         `json:"scope"`
	Query          string         `json:"query,omitempty"`
	NodeFilter     string         `json:"nodeFilter,omitempty"`
	AvailableNodes []string       `json:"availableNodes"`
	Summary        LogScanSummary `json:"summary"`
	Matches        []LogFileMatch `json:"matches"`
}

type LogScanOptions struct {
	Query            string
	Node             string
	Scope            string // nodes | pods | all
	MaxPerFile       int
	ContainerExec    executor.Executor
	ContainerBaseDir string
}

const defaultErrorGrepPattern = "error|fatal|panic|oom|killed process|pleg is not healthy|i/o error|call trace|segfault|timed out"

// RunLogScanner scans extracted support bundle node logs (kernel, kubelet, rke2-server, containerd)
// and optionally pod logs for error signatures or a custom keyword query.
// Prefers scanning inside the running code-server container (where Node Explorer extracts bundles),
// falling back to local extracted files when available.
func RunLogScanner(version model.Version, workspaceName string, opts LogScanOptions) (*DiagnosticReport, error) {
	query := strings.TrimSpace(opts.Query)
	if query == "" {
		return nil, fmt.Errorf("query parameter is required")
	}

	report := newReport("logs", workspaceName, version)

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
		Scope:          scope,
		Query:          query,
		NodeFilter:     strings.TrimSpace(opts.Node),
		AvailableNodes: []string{},
		Matches:        []LogFileMatch{},
	}

	// Priority 1: Scan inside the code-server container where Node Explorer extracts files
	if opts.ContainerExec != nil && opts.ContainerBaseDir != "" {
		if ok, err := scanLogsInContainer(opts.ContainerExec, opts.ContainerBaseDir, data, maxPerFile); err == nil && ok {
			data.Extracted = true
			data.ScanSource = "code-server"
			return finalizeLogReport(report, data), nil
		}
	}

	// Priority 2: Fallback to locally extracted support bundle directory
	if report.BundleContext == nil || !report.BundleContext.HasExtractedFiles || report.BundleContext.ExtractedDir == "" {
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityInfo,
			Category:   "logs",
			Title:      "Support bundle is not yet extracted",
			Message:    "Raw node/pod log scanning reads extracted bundle files from the Node Explorer container (or local extracted directory).",
			Suggestion: "Open the Node Explorer tab once for this version so sim-gui extracts the bundle (including nodes/*.zip) into code-server, then re-run Log Scanner.",
		})
		report.Counts = countFindings(report.Findings)
		report.Status = HealthStatusUnknown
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
	if scope == "pods" || scope == "all" {
		podLogsRoot := filepath.Join(root, "logs")
		_ = filepath.WalkDir(podLogsRoot, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".log") {
				return nil
			}
			rel, relErr := filepath.Rel(root, path)
			if relErr != nil {
				return nil
			}
			parts := strings.Split(filepath.ToSlash(rel), "/")
			ns := ""
			if len(parts) >= 2 {
				ns = parts[1]
			}
			targets = append(targets, targetFile{
				source:          "pod",
				nodeOrNamespace: ns,
				fileName:        d.Name(),
				absPath:         path,
				relPath:         filepath.ToSlash(rel),
			})
			return nil
		})
	}

	queryLower := strings.ToLower(data.Query)
	for _, tf := range targets {
		data.Summary.FilesScanned++
		total, lines := scanLogFile(tf.absPath, queryLower, maxPerFile)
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

func finalizeLogReport(report *DiagnosticReport, data *LogScannerData) *DiagnosticReport {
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
		sev := SeverityInfo
		if data.Query == "" {
			sev = SeverityWarning
		}
		report.Findings = append(report.Findings, Finding{
			Severity:   sev,
			Category:   "logs",
			Resource:   fmt.Sprintf("%d files matched", data.Summary.FilesMatched),
			Title:      fmt.Sprintf("Found %d matching log lines across %d files", data.Summary.TotalMatches, data.Summary.FilesMatched),
			Message:    fmt.Sprintf("Top match: %s (%d lines)", data.Matches[0].RelativePath, data.Matches[0].TotalMatches),
			Suggestion: "Open the matched file in Node Explorer or narrow the search using a specific keyword or node.",
		})
	}

	finalizeReport(report, data, fmt.Sprintf(
		"Scanned %d log files (source=%s, scope=%s): %d matches in %d files.",
		data.Summary.FilesScanned, defaultString(data.ScanSource, "local"), data.Scope, data.Summary.TotalMatches, data.Summary.FilesMatched,
	))
	return report
}

const containerLogScanScript = `
BASE="$1"
SCOPE="$2"
NODE_FILTER="$3"
QUERY="$4"
MAX_LINES="$5"
DEFAULT_PAT="$6"
MAX_FILES="$7"

if [ ! -d "$BASE" ]; then
  echo "NOT_FOUND"
  exit 0
fi

ROOT=""
if [ -d "$BASE/nodes" ] || [ -d "$BASE/logs" ]; then
  ROOT="$BASE"
else
  for d in "$BASE"/*; do
    if [ -d "$d/nodes" ] || [ -d "$d/logs" ]; then
      ROOT="$d"
      break
    fi
  done
fi

if [ -z "$ROOT" ]; then
  echo "NOT_FOUND"
  exit 0
fi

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
      tail -n "$MAX_LINES" "$TMPF" | cut -c1-420 | sed 's/^/LINE:/'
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
    POD_CNT=$(find "$ROOT/logs" -type f -name '*.log' 2>/dev/null | wc -l | tr -d ' ')
    SCANNED=$((SCANNED + POD_CNT))
    find "$ROOT/logs" -type f -name '*.log' 2>/dev/null | sort | while IFS= read -r f; do
      REL="${f#$ROOT/}"
      NS=$(echo "$REL" | cut -d'/' -f2)
      scan_file "pod" "$NS" "$f" "$REL"
    done
  fi
fi

echo "SCANNED:$SCANNED"
`

func scanLogsInContainer(exec executor.Executor, containerBaseDir string, data *LogScannerData, maxPerFile int) (bool, error) {
	stdout, _, err := exec.Exec([]string{
		"sh", "-c", containerLogScanScript, "_",
		containerBaseDir,
		data.Scope,
		data.NodeFilter,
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
				txt := raw[colonIdx+1:]
				if len(txt) > maxLineLength {
					txt = txt[:maxLineLength] + "..."
				}
				currentMatch.Lines = append(currentMatch.Lines, LogLineMatch{
					LineNumber: ln,
					Text:       txt,
				})
			}
		}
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
func scanLogFile(path, queryLower string, maxPerFile int) (int, []LogLineMatch) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil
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
		if len(text) > maxLineLength {
			text = text[:maxLineLength] + "..."
		}
		entry := LogLineMatch{LineNumber: lineNum, Text: text}
		if len(ring) < maxPerFile {
			ring = append(ring, entry)
		} else {
			copy(ring, ring[1:])
			ring[maxPerFile-1] = entry
		}
	}

	return total, ring
}

type LogTailOptions struct {
	Namespace        string
	PodName          string
	Container        string
	Node             string
	LogFile          string
	TailLines        int
	RuntimeExec      executor.Executor
	ContainerExec    executor.Executor
	ContainerBaseDir string
}

const containerLogTailScript = `
BASE="$1"
MODE="$2"
A="$3"
B="$4"
C="$5"
TAIL="$6"

if [ ! -d "$BASE" ]; then
  echo "NOT_EXTRACTED"
  exit 0
fi

ROOT=""
if [ -d "$BASE/nodes" ] || [ -d "$BASE/logs" ]; then
  ROOT="$BASE"
else
  for d in "$BASE"/*; do
    if [ -d "$d/nodes" ] || [ -d "$d/logs" ]; then
      ROOT="$d"
      break
    fi
  done
fi

if [ -z "$ROOT" ]; then
  echo "NOT_EXTRACTED"
  exit 0
fi

TARGET=""
if [ "$MODE" = "node" ]; then
  CAND="$ROOT/nodes/$A/logs/$B"
  if [ -f "$CAND" ]; then
    TARGET="$CAND"
  fi
elif [ "$MODE" = "pod" ]; then
  PDIR="$ROOT/logs/$A/$B"
  if [ -d "$PDIR" ]; then
    if [ -n "$C" ] && [ -f "$PDIR/$C.log" ]; then
      TARGET="$PDIR/$C.log"
    else
      for f in "$PDIR"/*.log; do
        [ -f "$f" ] || continue
        TARGET="$f"
        break
      done
    fi
  elif [ -f "$ROOT/logs/$A/$B.log" ]; then
    TARGET="$ROOT/logs/$A/$B.log"
  fi
fi

if [ -z "$TARGET" ]; then
  echo "FILE_NOT_FOUND"
  exit 0
fi

REL="${TARGET#$ROOT/}"
echo "PATH:$REL"
tail -n "$TAIL" "$TARGET"
`

// ReadLogTail reads the last N lines of a specific Pod log or Node log file.
// For runtime clusters, Pod logs are fetched via kubectl logs --tail=N.
// For support bundles, files are read from code-server first and local extracted dir second.
func ReadLogTail(version model.Version, opts LogTailOptions) (string, string, error) {
	tailLines := opts.TailLines
	if tailLines <= 0 {
		tailLines = 100
	}
	if tailLines > 300 {
		tailLines = 300
	}

	isNode := strings.TrimSpace(opts.Node) != "" && strings.TrimSpace(opts.LogFile) != ""
	isPod := strings.TrimSpace(opts.Namespace) != "" && strings.TrimSpace(opts.PodName) != ""
	if !isNode && !isPod {
		return "", "", fmt.Errorf("specify either (namespace + podName) or (node + logFile)")
	}

	if isNode {
		if err := utils.ValidatePathSegment("node", strings.TrimSpace(opts.Node)); err != nil {
			return "", "", err
		}
		if err := utils.ValidatePathSegment("logFile", strings.TrimSpace(opts.LogFile)); err != nil {
			return "", "", err
		}
	} else {
		if err := utils.ValidatePathSegment("namespace", strings.TrimSpace(opts.Namespace)); err != nil {
			return "", "", err
		}
		if err := utils.ValidatePathSegment("podName", strings.TrimSpace(opts.PodName)); err != nil {
			return "", "", err
		}
		if c := strings.TrimSpace(opts.Container); c != "" {
			if err := utils.ValidatePathSegment("container", c); err != nil {
				return "", "", err
			}
		}
	}

	// Runtime cluster pod logs via kubectl logs
	if version.Type == model.VersionTypeRuntime && isPod && opts.RuntimeExec != nil {
		if err := utils.ValidateK8sName("namespace", strings.TrimSpace(opts.Namespace)); err != nil {
			return "", "", err
		}
		if err := utils.ValidateK8sName("podName", strings.TrimSpace(opts.PodName)); err != nil {
			return "", "", err
		}
		args := []string{"logs", "-n", strings.TrimSpace(opts.Namespace), fmt.Sprintf("--tail=%d", tailLines)}
		if c := strings.TrimSpace(opts.Container); c != "" {
			if err := utils.ValidateK8sName("container", c); err != nil {
				return "", "", err
			}
			args = append(args, "-c", c)
		}
		args = append(args, "--", strings.TrimSpace(opts.PodName))
		stdout, stderr, err := utils.ExecKubectl(opts.RuntimeExec, args...)
		if err != nil {
			return "", "", fmt.Errorf("kubectl logs failed: %s", formatKubectlErr(err, stderr))
		}
		return fmt.Sprintf("pod/%s/%s (kubectl logs)", opts.Namespace, opts.PodName), stdout, nil
	}

	mode := "pod"
	argA, argB, argC := strings.TrimSpace(opts.Namespace), strings.TrimSpace(opts.PodName), strings.TrimSpace(opts.Container)
	if isNode {
		mode = "node"
		argA, argB, argC = strings.TrimSpace(opts.Node), filepath.Base(strings.TrimSpace(opts.LogFile)), ""
	}

	// Priority 1: code-server container
	if opts.ContainerExec != nil && opts.ContainerBaseDir != "" {
		stdout, _, err := opts.ContainerExec.Exec([]string{
			"sh", "-c", containerLogTailScript, "_",
			opts.ContainerBaseDir, mode, argA, argB, argC, strconv.Itoa(tailLines),
		}, nil)
		if err == nil {
			trimmed := strings.TrimSpace(stdout)
			if trimmed == "FILE_NOT_FOUND" {
				return "", "", fmt.Errorf("log file not found in extracted bundle for %s (%s/%s)", mode, argA, argB)
			}
			if strings.HasPrefix(stdout, "PATH:") {
				idx := strings.IndexByte(stdout, '\n')
				if idx > 0 {
					return strings.TrimSpace(strings.TrimPrefix(stdout[:idx], "PATH:")), stdout[idx+1:], nil
				}
				return strings.TrimSpace(strings.TrimPrefix(stdout, "PATH:")), "", nil
			}
		}
	}

	// Priority 2: local extracted dir
	ctx := InspectBundleContext(version)
	if ctx == nil || !ctx.HasExtractedFiles || ctx.ExtractedDir == "" {
		return "", "", fmt.Errorf("support bundle is not extracted yet; open Node Explorer once for version %s first", version.ID)
	}

	var targetPath string
	if isNode {
		cand := filepath.Join(ctx.ExtractedDir, "nodes", argA, "logs", argB)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			targetPath = cand
		}
	} else {
		pdir := filepath.Join(ctx.ExtractedDir, "logs", argA, argB)
		if argC != "" {
			cand := filepath.Join(pdir, argC+".log")
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				targetPath = cand
			}
		}
		if targetPath == "" {
			if entries, err := os.ReadDir(pdir); err == nil {
				for _, e := range entries {
					if !e.IsDir() && strings.HasSuffix(e.Name(), ".log") {
						targetPath = filepath.Join(pdir, e.Name())
						break
					}
				}
			}
		}
		if targetPath == "" {
			cand := filepath.Join(ctx.ExtractedDir, "logs", argA, argB+".log")
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				targetPath = cand
			}
		}
	}

	if targetPath == "" {
		return "", "", fmt.Errorf("log file not found in local extracted bundle for %s (%s/%s)", mode, argA, argB)
	}

	// Ensure resolved path (following symlinks) stays inside ExtractedDir
	realRoot, err := filepath.EvalSymlinks(ctx.ExtractedDir)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve bundle root: %w", err)
	}
	realTarget, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		return "", "", fmt.Errorf("failed to resolve log path: %w", err)
	}
	if !strings.HasPrefix(realTarget, realRoot+string(os.PathSeparator)) {
		return "", "", fmt.Errorf("refusing to read file outside extracted bundle root")
	}

	lines, err := readLastNLines(realTarget, tailLines)
	if err != nil {
		return "", "", err
	}
	rel, _ := filepath.Rel(ctx.ExtractedDir, targetPath)
	return filepath.ToSlash(rel), strings.Join(lines, "\n"), nil
}

func readLastNLines(path string, n int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	ring := make([]string, 0, n)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if len(ring) < n {
			ring = append(ring, line)
		} else {
			copy(ring, ring[1:])
			ring[n-1] = line
		}
	}
	return ring, scanner.Err()
}

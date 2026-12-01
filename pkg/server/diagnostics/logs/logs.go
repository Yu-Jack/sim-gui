package logs

import (
	"bufio"
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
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
	defaultTailLines       = 100
	maxLogReadLines        = 300
	defaultContextLines    = 25
	maxContextLines        = 150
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
	Extracted       bool           `json:"extracted"`
	ScanSource      string         `json:"scanSource,omitempty"` // code-server | local
	Scope           string         `json:"scope"`
	Query           string         `json:"query,omitempty"`
	NodeFilter      string         `json:"nodeFilter,omitempty"`
	NamespaceFilter string         `json:"namespaceFilter,omitempty"`
	PodFilter       string         `json:"podFilter,omitempty"`
	AvailableNodes  []string       `json:"availableNodes"`
	Summary         LogScanSummary `json:"summary"`
	Matches         []LogFileMatch `json:"matches"`
}

type LogScanOptions struct {
	Query            string
	Node             string
	Namespace        string
	Pod              string
	Scope            string // nodes | pods | all
	MaxPerFile       int
	MaxLineLength    int // 0 means no truncation
	ContainerExec    executor.Executor
	ContainerBaseDir string
}

const defaultErrorGrepPattern = "error|fatal|panic|oom|killed process|pleg is not healthy|i/o error|call trace|segfault|timed out"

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
	if scope == "pods" || scope == "all" {
		podLogsRoot := filepath.Join(root, "logs")
		podFilterLower := strings.ToLower(data.PodFilter)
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
		})
	}

	queryLower := strings.ToLower(data.Query)
	for _, tf := range targets {
		data.Summary.FilesScanned++
		total, lines := scanLogFile(tf.absPath, queryLower, maxPerFile, maxLineLen)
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

const shellFindBundleRoot = `
if [ ! -d "$BASE" ]; then
  echo "$NOT_FOUND_MARKER"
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
  echo "$NOT_FOUND_MARKER"
  exit 0
fi
`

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
func scanLogFile(path, queryLower string, maxPerFile, maxLineLen int) (int, []LogLineMatch) {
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
		entry := LogLineMatch{LineNumber: lineNum, Text: truncateLogLine(text, maxLineLen)}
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

type LogReadOptions struct {
	Path             string // Optional bundle-relative path (e.g. logs/<ns>/<pod>/<container>.log or nodes/<node>/logs/kubelet.log)
	Namespace        string
	PodName          string
	Container        string
	Node             string
	LogFile          string
	AroundLine       int // 1-based line number to center context around
	ContextLines     int // Lines before and after AroundLine (default 25, max 150)
	StartLine        int // 1-based inclusive start line
	EndLine          int // 1-based inclusive end line
	TailLines        int // Trailing lines when neither AroundLine nor StartLine/EndLine is set (default 100, max 300)
	RuntimeExec      executor.Executor
	ContainerExec    executor.Executor
	ContainerBaseDir string
}

type LogContentResult struct {
	Path       string `json:"path"`
	Mode       string `json:"mode"` // tail | range
	StartLine  int    `json:"startLine,omitempty"`
	EndLine    int    `json:"endLine,omitempty"`
	TotalLines int    `json:"totalLines,omitempty"`
	Content    string `json:"content"`
}

const containerLogReadScript = `
BASE="$1"
ADDR_MODE="$2"
A="$3"
B="$4"
C="$5"
READ_MODE="$6"
ARG1="$7"
ARG2="$8"
NOT_FOUND_MARKER="NOT_EXTRACTED"
` + shellFindBundleRoot + `
TARGET=""
if [ "$ADDR_MODE" = "path" ]; then
  CAND="$ROOT/$A"
  if [ -f "$CAND" ]; then
    TARGET="$CAND"
  fi
elif [ "$ADDR_MODE" = "node" ]; then
  CAND="$ROOT/nodes/$A/logs/$B"
  if [ -f "$CAND" ]; then
    TARGET="$CAND"
  fi
elif [ "$ADDR_MODE" = "pod" ]; then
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
TOTAL=$(wc -l < "$TARGET" | tr -d ' ')
echo "PATH:$REL"
echo "TOTAL:$TOTAL"
if [ "$READ_MODE" = "range" ]; then
  sed -n "${ARG1},${ARG2}p" "$TARGET"
else
  tail -n "$ARG1" "$TARGET"
fi
`

func resolveReadRange(opts LogReadOptions) (mode string, startLine, endLine, tailLines int) {
	if opts.AroundLine > 0 {
		ctx := opts.ContextLines
		if ctx <= 0 {
			ctx = defaultContextLines
		}
		if ctx > maxContextLines {
			ctx = maxContextLines
		}
		start := opts.AroundLine - ctx
		if start < 1 {
			start = 1
		}
		end := opts.AroundLine + ctx
		if end-start+1 > maxLogReadLines {
			end = start + maxLogReadLines - 1
		}
		return "range", start, end, 0
	}

	if opts.StartLine > 0 || opts.EndLine > 0 {
		start := opts.StartLine
		if start < 1 {
			start = 1
		}
		end := opts.EndLine
		if end < start {
			end = start + defaultTailLines - 1
		}
		if end-start+1 > maxLogReadLines {
			end = start + maxLogReadLines - 1
		}
		return "range", start, end, 0
	}

	tail := opts.TailLines
	if tail <= 0 {
		tail = defaultTailLines
	}
	if tail > maxLogReadLines {
		tail = maxLogReadLines
	}
	return "tail", 0, 0, tail
}

// ReadLogTail reads the last N lines of a specific Pod log or Node log file.
func ReadLogTail(version model.Version, opts LogTailOptions) (string, string, error) {
	res, err := ReadLogContent(version, LogReadOptions{
		Namespace:        opts.Namespace,
		PodName:          opts.PodName,
		Container:        opts.Container,
		Node:             opts.Node,
		LogFile:          opts.LogFile,
		TailLines:        opts.TailLines,
		RuntimeExec:      opts.RuntimeExec,
		ContainerExec:    opts.ContainerExec,
		ContainerBaseDir: opts.ContainerBaseDir,
	})
	if err != nil {
		return "", "", err
	}
	return res.Path, res.Content, nil
}

// ReadLogContent reads a line range, context around a line, or trailing lines of a specific
// Pod log, Node log file, or bundle-relative path (as returned by RunLogScanner).
func ReadLogContent(version model.Version, opts LogReadOptions) (*LogContentResult, error) {
	readMode, startLine, endLine, tailLines := resolveReadRange(opts)

	cleanPath := strings.TrimSpace(opts.Path)
	isPath := cleanPath != ""
	isNode := !isPath && strings.TrimSpace(opts.Node) != "" && strings.TrimSpace(opts.LogFile) != ""
	isPod := !isPath && !isNode && strings.TrimSpace(opts.Namespace) != "" && strings.TrimSpace(opts.PodName) != ""
	if !isPath && !isNode && !isPod {
		return nil, fmt.Errorf("specify path, (namespace + podName), or (node + logFile)")
	}

	var addrMode, argA, argB, argC string
	switch {
	case isPath:
		validated, err := utils.ValidateRelativeLogPath(cleanPath)
		if err != nil {
			return nil, err
		}
		addrMode = "path"
		argA = validated
	case isNode:
		if err := utils.ValidatePathSegment("node", strings.TrimSpace(opts.Node)); err != nil {
			return nil, err
		}
		if err := utils.ValidatePathSegment("logFile", strings.TrimSpace(opts.LogFile)); err != nil {
			return nil, err
		}
		addrMode = "node"
		argA = strings.TrimSpace(opts.Node)
		argB = filepath.Base(strings.TrimSpace(opts.LogFile))
	default:
		if err := utils.ValidatePathSegment("namespace", strings.TrimSpace(opts.Namespace)); err != nil {
			return nil, err
		}
		if err := utils.ValidatePathSegment("podName", strings.TrimSpace(opts.PodName)); err != nil {
			return nil, err
		}
		if c := strings.TrimSpace(opts.Container); c != "" {
			if err := utils.ValidatePathSegment("container", c); err != nil {
				return nil, err
			}
		}
		addrMode = "pod"
		argA = strings.TrimSpace(opts.Namespace)
		argB = strings.TrimSpace(opts.PodName)
		argC = strings.TrimSpace(opts.Container)
	}

	// Runtime cluster pod logs via kubectl logs (tail mode only)
	if version.Type == model.VersionTypeRuntime && isPod && opts.RuntimeExec != nil {
		if readMode == "range" {
			return nil, fmt.Errorf("line-range reading is only supported for extracted support bundles, not live runtime clusters")
		}
		if err := utils.ValidateK8sName("namespace", argA); err != nil {
			return nil, err
		}
		if err := utils.ValidateK8sName("podName", argB); err != nil {
			return nil, err
		}
		args := []string{"logs", "-n", argA, fmt.Sprintf("--tail=%d", tailLines)}
		if argC != "" {
			if err := utils.ValidateK8sName("container", argC); err != nil {
				return nil, err
			}
			args = append(args, "-c", argC)
		}
		args = append(args, "--", argB)
		stdout, stderr, err := utils.ExecKubectl(opts.RuntimeExec, args...)
		if err != nil {
			return nil, fmt.Errorf("kubectl logs failed: %s", common.FormatKubectlErr(err, stderr))
		}
		return &LogContentResult{
			Path:    fmt.Sprintf("pod/%s/%s (kubectl logs)", argA, argB),
			Mode:    "tail",
			Content: stdout,
		}, nil
	}

	// Priority 1: code-server container
	if opts.ContainerExec != nil && opts.ContainerBaseDir != "" {
		arg1, arg2 := strconv.Itoa(tailLines), ""
		if readMode == "range" {
			arg1, arg2 = strconv.Itoa(startLine), strconv.Itoa(endLine)
		}
		stdout, _, err := opts.ContainerExec.Exec([]string{
			"sh", "-c", containerLogReadScript, "_",
			opts.ContainerBaseDir, addrMode, argA, argB, argC, readMode, arg1, arg2,
		}, nil)
		if err == nil {
			trimmed := strings.TrimSpace(stdout)
			if trimmed == "FILE_NOT_FOUND" {
				return nil, fmt.Errorf("log file not found in extracted bundle for %s (%s)", addrMode, formatLogTargetLabel(addrMode, argA, argB))
			}
			if strings.HasPrefix(stdout, "PATH:") {
				return parseContainerLogReadOutput(stdout, readMode, startLine, endLine, tailLines), nil
			}
		}
	}

	// Priority 2: local extracted dir
	ctx := common.InspectBundleContext(version)
	if ctx == nil || !ctx.HasExtractedFiles || ctx.ExtractedDir == "" {
		return nil, fmt.Errorf("support bundle is not extracted yet; open Node Explorer once for version %s first", version.ID)
	}

	targetPath := resolveLocalLogTarget(ctx.ExtractedDir, addrMode, argA, argB, argC)
	if targetPath == "" {
		return nil, fmt.Errorf("log file not found in local extracted bundle for %s (%s)", addrMode, formatLogTargetLabel(addrMode, argA, argB))
	}

	realTarget, err := resolveContainedPath(ctx.ExtractedDir, targetPath)
	if err != nil {
		return nil, err
	}

	rel, _ := filepath.Rel(ctx.ExtractedDir, targetPath)
	relSlash := filepath.ToSlash(rel)

	if readMode == "range" {
		lines, totalLines, err := readLineRange(realTarget, startLine, endLine)
		if err != nil {
			return nil, err
		}
		actualEnd := startLine + len(lines) - 1
		if len(lines) == 0 {
			actualEnd = 0
		}
		return &LogContentResult{
			Path:       relSlash,
			Mode:       "range",
			StartLine:  startLine,
			EndLine:    actualEnd,
			TotalLines: totalLines,
			Content:    strings.Join(lines, "\n"),
		}, nil
	}

	lines, totalLines, err := readLastNLines(realTarget, tailLines)
	if err != nil {
		return nil, err
	}
	computedStart := totalLines - len(lines) + 1
	if len(lines) == 0 {
		computedStart = 0
	}
	return &LogContentResult{
		Path:       relSlash,
		Mode:       "tail",
		StartLine:  computedStart,
		EndLine:    totalLines,
		TotalLines: totalLines,
		Content:    strings.Join(lines, "\n"),
	}, nil
}

func formatLogTargetLabel(addrMode, argA, argB string) string {
	if addrMode == "path" {
		return argA
	}
	return argA + "/" + argB
}

func parseContainerLogReadOutput(stdout, readMode string, startLine, endLine, tailLines int) *LogContentResult {
	res := &LogContentResult{Mode: readMode}
	rest := stdout
	if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
		res.Path = strings.TrimSpace(strings.TrimPrefix(rest[:idx], "PATH:"))
		rest = rest[idx+1:]
	} else {
		res.Path = strings.TrimSpace(strings.TrimPrefix(rest, "PATH:"))
		rest = ""
	}
	if strings.HasPrefix(rest, "TOTAL:") {
		if idx := strings.IndexByte(rest, '\n'); idx >= 0 {
			res.TotalLines, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(rest[:idx], "TOTAL:")))
			rest = rest[idx+1:]
		} else {
			res.TotalLines, _ = strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(rest, "TOTAL:")))
			rest = ""
		}
	}
	res.Content = rest
	if readMode == "range" {
		res.StartLine = startLine
		actualEnd := endLine
		if res.TotalLines > 0 && actualEnd > res.TotalLines {
			actualEnd = res.TotalLines
		}
		res.EndLine = actualEnd
	} else if res.TotalLines > 0 {
		computedStart := res.TotalLines - tailLines + 1
		if computedStart < 1 {
			computedStart = 1
		}
		res.StartLine = computedStart
		res.EndLine = res.TotalLines
	}
	return res
}

func resolveLocalLogTarget(extractedDir, addrMode, argA, argB, argC string) string {
	switch addrMode {
	case "path":
		cand := filepath.Join(extractedDir, filepath.FromSlash(argA))
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	case "node":
		cand := filepath.Join(extractedDir, "nodes", argA, "logs", argB)
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	case "pod":
		pdir := filepath.Join(extractedDir, "logs", argA, argB)
		if argC != "" {
			cand := filepath.Join(pdir, argC+".log")
			if info, err := os.Stat(cand); err == nil && !info.IsDir() {
				return cand
			}
		}
		if entries, err := os.ReadDir(pdir); err == nil {
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".log") {
					return filepath.Join(pdir, e.Name())
				}
			}
		}
		cand := filepath.Join(extractedDir, "logs", argA, argB+".log")
		if info, err := os.Stat(cand); err == nil && !info.IsDir() {
			return cand
		}
	}
	return ""
}

func resolveContainedPath(rootDir, targetPath string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(rootDir)
	if err != nil {
		return "", fmt.Errorf("failed to resolve bundle root: %w", err)
	}
	realTarget, err := filepath.EvalSymlinks(targetPath)
	if err != nil {
		return "", fmt.Errorf("failed to resolve log path: %w", err)
	}
	if !strings.HasPrefix(realTarget, realRoot+string(os.PathSeparator)) {
		return "", fmt.Errorf("refusing to read file outside extracted bundle root")
	}
	return realTarget, nil
}

func readLineRange(path string, startLine, endLine int) ([]string, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	var lines []string
	total := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		total++
		if total >= startLine && total <= endLine {
			lines = append(lines, scanner.Text())
		}
	}
	return lines, total, scanner.Err()
}

func readLastNLines(path string, n int) ([]string, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()

	ring := make([]string, 0, n)
	total := 0
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		total++
		line := scanner.Text()
		if len(ring) < n {
			ring = append(ring, line)
		} else {
			copy(ring, ring[1:])
			ring[n-1] = line
		}
	}
	return ring, total, scanner.Err()
}

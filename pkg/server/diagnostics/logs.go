package diagnostics

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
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
	Scope          string         `json:"scope"`
	Query          string         `json:"query,omitempty"`
	NodeFilter     string         `json:"nodeFilter,omitempty"`
	AvailableNodes []string       `json:"availableNodes"`
	Summary        LogScanSummary `json:"summary"`
	Matches        []LogFileMatch `json:"matches"`
}

type LogScanOptions struct {
	Query      string
	Node       string
	Scope      string // nodes | pods | all
	MaxPerFile int
}

// RunLogScanner scans extracted support bundle node logs (kernel, kubelet, rke2-server, containerd)
// and optionally pod logs for error signatures or a custom keyword query.
func RunLogScanner(version model.Version, workspaceName string, opts LogScanOptions) (*DiagnosticReport, error) {
	report := &DiagnosticReport{
		Module:        "logs",
		Workspace:     workspaceName,
		VersionID:     version.ID,
		GeneratedAt:   time.Now().UTC(),
		Findings:      []Finding{},
		BundleContext: InspectBundleContext(version),
	}

	scope := strings.ToLower(strings.TrimSpace(opts.Scope))
	if scope != "nodes" && scope != "pods" && scope != "all" {
		if strings.TrimSpace(opts.Query) != "" {
			scope = "all"
		} else {
			scope = "nodes"
		}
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
		Query:          strings.TrimSpace(opts.Query),
		NodeFilter:     strings.TrimSpace(opts.Node),
		AvailableNodes: []string{},
		Matches:        []LogFileMatch{},
	}

	if report.BundleContext == nil || !report.BundleContext.HasExtractedFiles || report.BundleContext.ExtractedDir == "" {
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityInfo,
			Category:   "logs",
			Title:      "Support bundle is not yet extracted on disk",
			Message:    "Raw node/pod log scanning reads files from the extracted support bundle directory.",
			Suggestion: "Open the Node Explorer tab once for this version to recursively extract the bundle (including nodes/*.zip), then re-run Log Scanner.",
		})
		report.Counts = countFindings(report.Findings)
		report.Status = HealthStatusUnknown
		report.Data = data
		report.Summary = "Support bundle files are not extracted yet; open Node Explorer to extract first."
		return report, nil
	}

	data.Extracted = true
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
			// Also include other .log files in nodes/<node>/logs/
			if entries, err := os.ReadDir(logDir); err == nil {
				for _, e := range entries {
					if e.IsDir() || seen[e.Name()] || !strings.HasSuffix(e.Name(), ".log") {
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

	report.Counts = countFindings(report.Findings)
	report.Status = computeHealthStatus(report.Counts)
	report.Data = data
	report.Summary = fmt.Sprintf(
		"Scanned %d log files (scope=%s): %d matches in %d files.",
		data.Summary.FilesScanned, data.Scope, data.Summary.TotalMatches, data.Summary.FilesMatched,
	)

	return report, nil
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

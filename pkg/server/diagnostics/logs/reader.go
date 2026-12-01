package logs

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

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

package logs

import "github.com/Yu-Jack/sim-gui/pkg/executor"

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

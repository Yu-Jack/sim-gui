package logs

import (
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunLogScanner_NodeAndPodLogs(t *testing.T) {
	tmpDir := t.TempDir()
	nodeLogDir := filepath.Join(tmpDir, "supportbundle_l", "nodes", "node-1", "logs")
	podLogDir := filepath.Join(tmpDir, "supportbundle_l", "logs", "longhorn-system")
	if err := os.MkdirAll(nodeLogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(podLogDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(nodeLogDir, "kubelet.log"), []byte("info ok\nE0924 PLEG is not healthy on node-1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(podLogDir, "instance-manager-abc.log"), []byte("replica pvc-bad-r-1 error: connection reset\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	version := model.Version{
		ID:   "v1",
		Type: model.VersionTypeSupportBundle,
		Path: tmpDir,
	}

	// Empty query should return an error
	if _, err := RunLogScanner(version, "sample-ws", LogScanOptions{}); err == nil {
		t.Fatalf("expected error when query is empty")
	}

	// Keyword query across node + pod logs
	report, err := RunLogScanner(version, "sample-ws", LogScanOptions{Query: "PLEG"})
	if err != nil {
		t.Fatalf("RunLogScanner failed: %v", err)
	}
	data := report.Data.(*LogScannerData)
	if !data.Extracted || data.Summary.FilesMatched != 1 || data.Summary.TotalMatches != 1 {
		t.Fatalf("unexpected log scan result: %+v", data)
	}

	// Keyword query across all (node + pod) logs
	qReport, err := RunLogScanner(version, "sample-ws", LogScanOptions{Query: "pvc-bad-r-1"})
	if err != nil {
		t.Fatalf("RunLogScanner query failed: %v", err)
	}
	qData := qReport.Data.(*LogScannerData)
	if qData.Summary.FilesMatched != 1 || qData.Matches[0].Source != "pod" {
		t.Fatalf("expected pod match for pvc-bad-r-1, got %+v", qData)
	}

	md := common.FormatMarkdown(qReport)
	if !strings.Contains(md, "instance-manager-abc.log") || !strings.Contains(md, "pvc-bad-r-1") {
		t.Errorf("unexpected markdown: %s", md)
	}
}

type staticExec struct {
	Stdout string
}

func (s *staticExec) Exec(_ []string, _ []string) (string, string, error) {
	return s.Stdout, "", nil
}

func TestRunLogScanner_PrefersCodeServerContainer(t *testing.T) {
	exec := &staticExec{
		Stdout: strings.Join([]string{
			"ROOT:/home/coder/project/sample-ws-v1/supportbundle_123",
			"NODE:node-1",
			"FILE:node|node-1|nodes/node-1/logs/kubelet.log|2",
			"LINE:42:E1003 PLEG is not healthy",
			"LINE:99:E1003 I/O error on disk",
			"SCANNED:5",
		}, "\n"),
	}

	report, err := RunLogScanner(model.Version{
		ID:   "v1",
		Type: model.VersionTypeSupportBundle,
		Path: "/nonexistent/local/path",
	}, "sample-ws", LogScanOptions{
		Query:            "PLEG",
		ContainerExec:    exec,
		ContainerBaseDir: "/home/coder/project/sample-ws-v1",
	})
	if err != nil {
		t.Fatalf("RunLogScanner container mode failed: %v", err)
	}

	data := report.Data.(*LogScannerData)
	if !data.Extracted || data.ScanSource != "code-server" {
		t.Fatalf("expected extracted=true scanSource=code-server, got %+v", data)
	}
	if len(data.AvailableNodes) != 1 || data.AvailableNodes[0] != "node-1" {
		t.Fatalf("unexpected available nodes: %v", data.AvailableNodes)
	}
	if data.Summary.FilesMatched != 1 || data.Summary.TotalMatches != 2 || len(data.Matches[0].Lines) != 2 {
		t.Fatalf("unexpected container matches: %+v", data)
	}
}

func TestReadLogTail_LocalAndContainer(t *testing.T) {
	tmpDir := t.TempDir()
	nodeLogDir := filepath.Join(tmpDir, "supportbundle_t", "nodes", "node-1", "logs")
	if err := os.MkdirAll(nodeLogDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nodeLogDir, "kubelet.log"), []byte("line1\nline2\nline3\nline4\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	res, err := ReadLogContent(model.Version{
		ID:   "v1",
		Type: model.VersionTypeSupportBundle,
		Path: tmpDir,
	}, LogReadOptions{
		Node:      "node-1",
		LogFile:   "kubelet.log",
		TailLines: 2,
	})
	if err != nil {
		t.Fatalf("ReadLogContent local failed: %v", err)
	}
	if res.Path != "nodes/node-1/logs/kubelet.log" || res.Content != "line3\nline4" {
		t.Fatalf("unexpected local tail result: path=%q out=%q", res.Path, res.Content)
	}

	cExec := &staticExec{Stdout: "PATH:logs/longhorn-system/im-1.log\nerrA\nerrB\n"}
	cRes, err := ReadLogContent(model.Version{
		ID:   "v1",
		Type: model.VersionTypeSupportBundle,
		Path: "/nonexistent",
	}, LogReadOptions{
		Namespace:        "longhorn-system",
		PodName:          "im-1",
		TailLines:        10,
		ContainerExec:    cExec,
		ContainerBaseDir: "/home/coder/project/sample-ws-v1",
	})
	if err != nil {
		t.Fatalf("ReadLogContent container failed: %v", err)
	}
	if cRes.Path != "logs/longhorn-system/im-1.log" || strings.TrimSpace(cRes.Content) != "errA\nerrB" {
		t.Fatalf("unexpected container tail result: path=%q out=%q", cRes.Path, cRes.Content)
	}

	// Path traversal attempts must be rejected
	if _, err := ReadLogContent(model.Version{ID: "v1", Type: model.VersionTypeSupportBundle, Path: tmpDir}, LogReadOptions{
		Namespace: "../../etc",
		PodName:   "passwd",
	}); err == nil {
		t.Errorf("expected path traversal in namespace to be rejected")
	}
	if _, err := ReadLogContent(model.Version{ID: "v1", Type: model.VersionTypeSupportBundle, Path: tmpDir}, LogReadOptions{
		Node:    "../other",
		LogFile: "kubelet.log",
	}); err == nil {
		t.Errorf("expected path traversal in node to be rejected")
	}
}

func TestRunLogScanner_NamespacePodFilterAndMaxLineLength(t *testing.T) {
	tmpDir := t.TempDir()
	podA := filepath.Join(tmpDir, "supportbundle_f", "logs", "longhorn-system", "csi-plugin-1")
	podB := filepath.Join(tmpDir, "supportbundle_f", "logs", "default", "virt-launcher-vm1")
	for _, dir := range []string{podA, podB} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	longLine := "virt-launcher-vm1 " + strings.Repeat("x", 100)
	if err := os.WriteFile(filepath.Join(podA, "csi.log"), []byte(longLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(podB, "compute.log"), []byte(longLine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	version := model.Version{ID: "v1", Type: model.VersionTypeSupportBundle, Path: tmpDir}

	// Filter by namespace=default should exclude longhorn-system
	rep, err := RunLogScanner(version, "ws", LogScanOptions{
		Query:         "virt-launcher-vm1",
		Scope:         "pods",
		Namespace:     "default",
		MaxLineLength: 30,
	})
	if err != nil {
		t.Fatalf("RunLogScanner failed: %v", err)
	}
	data := rep.Data.(*LogScannerData)
	if data.Summary.FilesMatched != 1 || data.Matches[0].NodeOrNamespace != "default" {
		t.Fatalf("expected only default namespace match, got %+v", data.Matches)
	}
	if got := data.Matches[0].Lines[0].Text; len(got) != 33 || !strings.HasSuffix(got, "...") {
		t.Errorf("expected line truncated to 30+..., got len=%d %q", len(got), got)
	}

	// Filter by pod substring across namespaces
	repPod, err := RunLogScanner(version, "ws", LogScanOptions{
		Query: "virt-launcher-vm1",
		Scope: "pods",
		Pod:   "csi-plugin",
	})
	if err != nil {
		t.Fatalf("RunLogScanner pod filter failed: %v", err)
	}
	dataPod := repPod.Data.(*LogScannerData)
	if dataPod.Summary.FilesMatched != 1 || dataPod.Matches[0].NodeOrNamespace != "longhorn-system" {
		t.Fatalf("expected only csi-plugin match, got %+v", dataPod.Matches)
	}
	if got := dataPod.Matches[0].Lines[0].Text; got != longLine {
		t.Errorf("expected full line when MaxLineLength=0, got len=%d", len(got))
	}
}

func TestRunLogScanner_RecordsOverlongLineWarning(t *testing.T) {
	tmpDir := t.TempDir()
	logDir := filepath.Join(tmpDir, "supportbundle_long", "nodes", "node-1", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Exceeds bufio.Scanner 1 MiB token limit
	hugeLine := strings.Repeat("A", 1024*1024+128) + "\n"
	if err := os.WriteFile(filepath.Join(logDir, "kubelet.log"), []byte(hugeLine), 0o644); err != nil {
		t.Fatal(err)
	}

	version := model.Version{ID: "v1", Type: model.VersionTypeSupportBundle, Path: tmpDir}
	rep, err := RunLogScanner(version, "ws", LogScanOptions{Query: "needle", Scope: "nodes"})
	if err != nil {
		t.Fatalf("RunLogScanner failed: %v", err)
	}
	if len(rep.Warnings) == 0 {
		t.Fatalf("expected warning for overlong log line, got none")
	}
	if rep.Status != common.HealthStatusUnknown {
		t.Fatalf("expected status unknown when log scan has warnings, got %q", rep.Status)
	}
}

func TestReadLogContent_PathAndLineRange(t *testing.T) {
	tmpDir := t.TempDir()
	podDir := filepath.Join(tmpDir, "supportbundle_r", "logs", "default", "vm-pod")
	if err := os.MkdirAll(podDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "L1\nL2\nL3\nL4\nL5\nL6\nL7\n"
	if err := os.WriteFile(filepath.Join(podDir, "compute.log"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	version := model.Version{ID: "v1", Type: model.VersionTypeSupportBundle, Path: tmpDir}

	// AroundLine + ContextLines using exact relative path
	res, err := ReadLogContent(version, LogReadOptions{
		Path:         "logs/default/vm-pod/compute.log",
		AroundLine:   4,
		ContextLines: 1,
	})
	if err != nil {
		t.Fatalf("ReadLogContent aroundLine failed: %v", err)
	}
	if res.Mode != "range" || res.StartLine != 3 || res.EndLine != 5 || res.TotalLines != 7 || res.Content != "L3\nL4\nL5" {
		t.Fatalf("unexpected range result: %+v", res)
	}

	// Explicit StartLine / EndLine
	res2, err := ReadLogContent(version, LogReadOptions{
		Path:      "logs/default/vm-pod/compute.log",
		StartLine: 6,
		EndLine:   10,
	})
	if err != nil {
		t.Fatalf("ReadLogContent start/end failed: %v", err)
	}
	if res2.StartLine != 6 || res2.EndLine != 7 || res2.Content != "L6\nL7" {
		t.Fatalf("unexpected start/end result: %+v", res2)
	}

	// Container mode parsing with PATH + TOTAL
	cExec := &staticExec{Stdout: "PATH:logs/default/vm-pod/compute.log\nTOTAL:7\nL3\nL4\nL5\n"}
	cRes, err := ReadLogContent(model.Version{ID: "v1", Type: model.VersionTypeSupportBundle, Path: "/nonexistent"}, LogReadOptions{
		Path:             "logs/default/vm-pod/compute.log",
		StartLine:        3,
		EndLine:          5,
		ContainerExec:    cExec,
		ContainerBaseDir: "/home/coder/project/ws-v1",
	})
	if err != nil {
		t.Fatalf("ReadLogContent container failed: %v", err)
	}
	if cRes.TotalLines != 7 || cRes.StartLine != 3 || cRes.EndLine != 5 || strings.TrimSpace(cRes.Content) != "L3\nL4\nL5" {
		t.Fatalf("unexpected container range result: %+v", cRes)
	}

	// Path traversal or non-log root must be rejected
	for _, bad := range []string{"../etc/passwd", "logs/../../etc/passwd", "/etc/passwd", "yamls/nodes.yaml"} {
		if _, err := ReadLogContent(version, LogReadOptions{Path: bad, TailLines: 10}); err == nil {
			t.Errorf("expected invalid path %q to be rejected", bad)
		}
	}
}

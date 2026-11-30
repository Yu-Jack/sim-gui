package diagnostics

import (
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

	md := FormatMarkdown(qReport)
	if !strings.Contains(md, "instance-manager-abc.log") || !strings.Contains(md, "pvc-bad-r-1") {
		t.Errorf("unexpected markdown: %s", md)
	}
}

type staticExec struct {
	stdout string
}

func (s *staticExec) Exec(_ []string, _ []string) (string, string, error) {
	return s.stdout, "", nil
}

func TestRunLogScanner_PrefersCodeServerContainer(t *testing.T) {
	exec := &staticExec{
		stdout: strings.Join([]string{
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

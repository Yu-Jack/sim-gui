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

	// Default error scan (nodes scope)
	report, err := RunLogScanner(version, "sample-ws", LogScanOptions{})
	if err != nil {
		t.Fatalf("RunLogScanner failed: %v", err)
	}
	data := report.Data.(*LogScannerData)
	if !data.Extracted || data.Summary.FilesMatched != 1 || data.Summary.TotalMatches != 1 {
		t.Fatalf("unexpected node log scan result: %+v", data)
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

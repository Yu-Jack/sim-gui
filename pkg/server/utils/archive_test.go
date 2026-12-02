package utils

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createTestZip(t *testing.T, entries map[string]string) string {
	t.Helper()
	zipPath := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatalf("create zip failed: %v", err)
	}
	zw := zip.NewWriter(f)
	for name, content := range entries {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip create %s failed: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("zip write %s failed: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close failed: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("file close failed: %v", err)
	}
	return zipPath
}

func TestUnzipWithBudget_ByteLimit(t *testing.T) {
	zipPath := createTestZip(t, map[string]string{
		"a.txt": strings.Repeat("A", 100),
		"b.txt": strings.Repeat("B", 100),
	})

	dest := t.TempDir()
	err := UnzipWithBudget(zipPath, dest, &ExtractBudget{MaxBytes: 150, MaxFiles: 10})
	if err == nil || !strings.Contains(err.Error(), "exceeded maximum size") {
		t.Fatalf("expected max size error, got: %v", err)
	}
}

func TestUnzipWithBudget_FileCountLimit(t *testing.T) {
	zipPath := createTestZip(t, map[string]string{
		"a.txt": "1",
		"b.txt": "2",
		"c.txt": "3",
	})

	dest := t.TempDir()
	err := UnzipWithBudget(zipPath, dest, &ExtractBudget{MaxBytes: 1024, MaxFiles: 2})
	if err == nil || !strings.Contains(err.Error(), "exceeded maximum entry count") {
		t.Fatalf("expected max entry count error, got: %v", err)
	}
}

func TestUnzipWithBudget_RejectsPathTraversal(t *testing.T) {
	zipPath := createTestZip(t, map[string]string{
		"../escape.txt": "nope",
	})

	dest := t.TempDir()
	err := UnzipWithBudget(zipPath, dest, NewDefaultExtractBudget())
	if err == nil || !strings.Contains(err.Error(), "illegal archive entry path") {
		t.Fatalf("expected path traversal error, got: %v", err)
	}
}

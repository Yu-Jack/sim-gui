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

func TestUnzipWithBudget_ExactLimits(t *testing.T) {
	zipPath := createTestZip(t, map[string]string{
		"a.txt": "abc",
		"b.txt": "de",
	})
	dest := t.TempDir()
	budget := &ExtractBudget{MaxBytes: 5, MaxFiles: 2}
	if err := UnzipWithBudget(zipPath, dest, budget); err != nil {
		t.Fatalf("expected archive at both limits to succeed: %v", err)
	}
	for name, want := range map[string]string{"a.txt": "abc", "b.txt": "de"} {
		got, err := os.ReadFile(filepath.Join(dest, name))
		if err != nil || string(got) != want {
			t.Errorf("%s: got %q, err %v; want %q", name, got, err, want)
		}
	}
}

func TestUnzipWithBudget_SkipsSymlinks(t *testing.T) {
	zipPath := filepath.Join(t.TempDir(), "test.zip")
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	header := &zip.FileHeader{Name: "link"}
	header.SetMode(os.ModeSymlink | 0o777)
	w, err := zw.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("target")); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	dest := t.TempDir()
	if err := UnzipWithBudget(zipPath, dest, NewDefaultExtractBudget()); err != nil {
		t.Fatalf("extract archive: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dest, "link")); !os.IsNotExist(err) {
		t.Fatalf("expected symlink entry to be skipped, got error %v", err)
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

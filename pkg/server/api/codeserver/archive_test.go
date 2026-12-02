package codeserver

import (
	"archive/tar"
	"bytes"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

func buildTestTar(t *testing.T, entries map[string]string) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for name, content := range entries {
		hdr := &tar.Header{
			Name:     name,
			Mode:     0o644,
			Size:     int64(len(content)),
			Typeflag: tar.TypeReg,
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %s: %v", name, err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("write tar body %s: %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	return &buf
}

func TestSafeExtractTarStream_EnforcesBudget(t *testing.T) {
	buf := buildTestTar(t, map[string]string{
		"logs/a.log": strings.Repeat("x", 128),
		"logs/b.log": strings.Repeat("y", 128),
	})

	err := safeExtractTarStream(buf, t.TempDir(), &utils.ExtractBudget{MaxBytes: 200, MaxFiles: 10})
	if err == nil || !strings.Contains(err.Error(), "exceeded maximum size") {
		t.Fatalf("expected max size error, got: %v", err)
	}
}

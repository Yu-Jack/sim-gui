package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveCodeServerDirectoryIsScoped(t *testing.T) {
	root := t.TempDir()
	for _, user := range []string{"github-101", "github-202"} {
		dir := filepath.Join(root, user, "example", "v1")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(dir, "file"), []byte("example"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	svc := &Service{UserKey: "github-101", EditorProjectDir: root}
	if err := svc.RemoveCodeServerDirectory(context.Background(), "example", "v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "github-101", "example", "v1")); !os.IsNotExist(err) {
		t.Fatalf("editor directory was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "github-202", "example", "v1", "file")); err != nil {
		t.Fatalf("other user's editor directory was affected: %v", err)
	}
}

func TestCodeServerPathUsesCurrentUser(t *testing.T) {
	svc := &Service{UserKey: "github-101"}
	if got := svc.CodeServerPath("example", "v1"); got != "/home/coder/project/github-101/example/v1" {
		t.Fatalf("unexpected editor folder: %s", got)
	}
}

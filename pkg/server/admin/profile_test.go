package admin

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestRecordLoginRejectsUnsafeValues(t *testing.T) {
	root := t.TempDir()
	for _, login := range []string{"", "../etc", "bad name", "<script>"} {
		RecordLogin(root, "github-1", login)
	}
	if got := ReadLogin(root, "github-1"); got != "" {
		t.Fatalf("unsafe login stored: %q", got)
	}
	RecordLogin(root, "../outside", "example-user")
	if _, err := os.Stat(filepath.Join(root, "outside")); !os.IsNotExist(err) {
		t.Fatal("login recorded for an invalid user directory")
	}
	RecordLogin(root, "github-1", "example-user")
	RecordLogin(root, "github-1", "renamed-user")
	if got := ReadLogin(root, "github-1"); got != "renamed-user" {
		t.Fatalf("login not updated: %q", got)
	}
}

func TestProfileContainsOnlyIDAndLogin(t *testing.T) {
	root := t.TempDir()
	RecordLogin(root, "github-7", "example-user")
	path := filepath.Join(root, "users", "github-7", "profile.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil || len(fields) != 2 || fields["id"] != float64(7) || fields["login"] != "example-user" {
		t.Fatalf("unexpected profile: %s, %v", data, err)
	}
	if err := os.WriteFile(path, []byte(`{"id":8,"login":"example-user"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := ReadLogin(root, "github-7"); got != "" {
		t.Fatalf("profile for a different ID was trusted: %q", got)
	}
}

func TestFindUserByLogin(t *testing.T) {
	root := t.TempDir()
	RecordLogin(root, "github-7", "example-user")
	user, ok, err := FindUserByLogin(root, "EXAMPLE-USER")
	if err != nil || !ok || user != "github-7" {
		t.Fatalf("FindUserByLogin = %q, %t, %v", user, ok, err)
	}
	if _, ok, err := FindUserByLogin(root, "unknown-user"); err != nil || ok {
		t.Fatalf("unknown login found: %t, %v", ok, err)
	}
	if _, ok, err := FindUserByLogin(root, "../outside"); err != nil || ok {
		t.Fatalf("invalid login found: %t, %v", ok, err)
	}
}

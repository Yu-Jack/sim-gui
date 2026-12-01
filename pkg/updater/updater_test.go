package updater

import "testing"

func TestGetCurrentCommit_UsesBuildCommit(t *testing.T) {
	orig := BuildCommit
	t.Cleanup(func() { BuildCommit = orig })

	BuildCommit = "1234567890abcdef1234567890abcdef12345678"
	u := NewUpdater("Yu-Jack", "sim-gui", "main", 0)

	got, err := u.getCurrentCommit()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != BuildCommit {
		t.Fatalf("expected %q, got %q", BuildCommit, got)
	}
}

func TestShortCommit(t *testing.T) {
	if got := shortCommit("1234567890"); got != "1234567" {
		t.Fatalf("expected 1234567, got %q", got)
	}
	if got := shortCommit("abc"); got != "abc" {
		t.Fatalf("expected abc, got %q", got)
	}
}

func TestCurrentVersion(t *testing.T) {
	origVer, origCommit := BuildVersion, BuildCommit
	t.Cleanup(func() {
		BuildVersion = origVer
		BuildCommit = origCommit
	})

	BuildVersion = "v0.3.0-rc1"
	BuildCommit = "1234567890abcdef"
	if got := CurrentVersion(); got != "v0.3.0-rc1" {
		t.Fatalf("expected v0.3.0-rc1, got %q", got)
	}

	BuildVersion = ""
	if got := CurrentVersion(); got != "dev-1234567" {
		t.Fatalf("expected dev-1234567, got %q", got)
	}
}

package codeserver

import (
	"net/url"
	"testing"
)

func TestBuildCodeServerFolderURL(t *testing.T) {
	got := buildCodeServerFolderURL("http://127.0.0.1:49152", "/home/coder/project/test-v1")
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("failed to parse URL %q: %v", got, err)
	}
	if parsed.Query().Get("folder") != "/home/coder/project/test-v1" {
		t.Fatalf("expected folder query param /home/coder/project/test-v1, got %q", parsed.Query().Get("folder"))
	}
}

package admin

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

type uploadStateList struct {
	sessions []service.UploadState
}

func (s *uploadStateList) Create(service.UploadState) error { return nil }
func (s *uploadStateList) Get(string, string) (service.UploadState, error) {
	return service.UploadState{}, os.ErrNotExist
}
func (s *uploadStateList) Update(string, string, func(*service.UploadState) error) error {
	return os.ErrNotExist
}
func (s *uploadStateList) List(string) ([]service.UploadState, error) { return s.sessions, nil }
func (s *uploadStateList) Delete(string, string) error                { return os.ErrNotExist }

func TestAddUploadStorageUsesCRDMetadataWithoutManifest(t *testing.T) {
	root := t.TempDir()
	uploadRoot := filepath.Join(root, "uploads")
	id := strings.Repeat("a", 64)
	sessionDir := filepath.Join(uploadRoot, id)
	if err := os.MkdirAll(sessionDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessionDir, "chunk-0-0"), []byte("fictional chunk"), 0o600); err != nil {
		t.Fatal(err)
	}

	storage := &userStorage{
		workspaceBytes:     make(map[string]uint64),
		pendingUploadBytes: make(map[string]uint64),
		versionBytes:       make(map[string]map[string]uint64),
	}
	states := &uploadStateList{sessions: []service.UploadState{{
		ID: id, Owner: "github-123", Workspace: "example",
	}}}
	if err := addUploadStorage(storage, uploadRoot, "github-123", states); err != nil {
		t.Fatal(err)
	}
	if storage.pendingUploadBytes["example"] == 0 || storage.userBytes == 0 {
		t.Fatalf("CRD-backed upload storage was not accounted: %+v", storage)
	}
	if _, err := os.Stat(filepath.Join(sessionDir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("test session unexpectedly has a manifest: %v", err)
	}
}

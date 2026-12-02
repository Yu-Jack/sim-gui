package jsonstore

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestJSONStore_WriteFailureDoesNotMutateMemory(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "data.json")

	st, err := NewJSONStore(storePath)
	if err != nil {
		t.Fatalf("NewJSONStore failed: %v", err)
	}

	if err := st.CreateWorkspace(model.Workspace{Name: "ws1", DisplayName: "Initial"}); err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	// Make parent directory read-only so atomic temp-file creation fails.
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatalf("chmod failed: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	if err := st.CreateWorkspace(model.Workspace{Name: "ws2"}); err == nil {
		t.Fatalf("expected CreateWorkspace to fail in read-only dir")
	}
	if _, err := st.GetWorkspace("ws2"); !os.IsNotExist(err) {
		t.Fatalf("failed CreateWorkspace mutated in-memory state: err=%v", err)
	}

	if err := st.MutateWorkspace("ws1", func(ws *model.Workspace) error {
		ws.DisplayName = "Changed"
		return nil
	}); err == nil {
		t.Fatalf("expected MutateWorkspace to fail in read-only dir")
	}
	ws1, err := st.GetWorkspace("ws1")
	if err != nil || ws1.DisplayName != "Initial" {
		t.Fatalf("failed MutateWorkspace mutated in-memory state: ws=%+v err=%v", ws1, err)
	}

	if err := st.DeleteWorkspace("ws1"); err == nil {
		t.Fatalf("expected DeleteWorkspace to fail in read-only dir")
	}
	if _, err := st.GetWorkspace("ws1"); err != nil {
		t.Fatalf("failed DeleteWorkspace removed in-memory workspace: err=%v", err)
	}
}

func TestJSONStore_ConcurrentMutateWorkspacePreservesAllUpdates(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "data.json")

	st, err := NewJSONStore(storePath)
	if err != nil {
		t.Fatalf("NewJSONStore failed: %v", err)
	}

	if err := st.CreateWorkspace(model.Workspace{Name: "ws1", DisplayName: "ws1"}); err != nil {
		t.Fatalf("CreateWorkspace failed: %v", err)
	}

	const workers = 16
	var wg sync.WaitGroup
	errs := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs <- st.MutateWorkspace("ws1", func(ws *model.Workspace) error {
				ws.Versions = append(ws.Versions, model.Version{ID: fmt.Sprintf("v%d", idx)})
				return nil
			})
		}(i)
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("MutateWorkspace failed: %v", err)
		}
	}

	// Reload from disk to verify atomic persistence matches memory.
	reloaded, err := NewJSONStore(storePath)
	if err != nil {
		t.Fatalf("reload NewJSONStore failed: %v", err)
	}
	ws, err := reloaded.GetWorkspace("ws1")
	if err != nil {
		t.Fatalf("GetWorkspace failed: %v", err)
	}
	if len(ws.Versions) != workers {
		t.Fatalf("expected %d versions after concurrent mutations, got %d", workers, len(ws.Versions))
	}

	// Verify no leftover temp files in directory.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "data.json" {
		t.Fatalf("unexpected leftover files in store dir: %v", entries)
	}
}

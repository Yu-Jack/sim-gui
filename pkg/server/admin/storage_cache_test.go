package admin

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestStorageCacheSharedAndUnavailable(t *testing.T) {
	root := t.TempDir()
	userDir := filepath.Join(root, "users", "local")
	if err := os.MkdirAll(userDir, 0700); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "users"))
	if err != nil {
		t.Fatal(err)
	}
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	first, second := NewHandler(root, nil), NewHandler(root, nil)
	first.cache, second.cache = clientA, clientB
	before := first.storageSnapshotFor(context.Background(), entries).users["local"].userBytes
	if err := os.WriteFile(filepath.Join(userDir, "example"), make([]byte, 8192), 0600); err != nil {
		t.Fatal(err)
	}
	if got := second.storageSnapshotFor(context.Background(), entries).users["local"].userBytes; got != before {
		t.Fatalf("second handler did not use shared snapshot: got %d, want %d", got, before)
	}
	server.FastForward(storageCacheTTL)
	after := second.storageSnapshotFor(context.Background(), entries).users["local"].userBytes
	if after <= before {
		t.Fatalf("expired cache did not rescan: before=%d after=%d", before, after)
	}
	if err := os.Remove(filepath.Join(userDir, "example")); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if got := first.storageSnapshotFor(context.Background(), entries).users["local"].userBytes; got != before {
		t.Fatalf("unavailable cache did not rescan: got %d, want %d", got, before)
	}
}

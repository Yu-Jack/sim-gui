package executor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type stubExecutor struct {
	calls  int
	stdout string
	stderr string
	err    error
}

func (s *stubExecutor) Exec(command []string, env []string) (string, string, error) {
	s.calls++
	return s.stdout, s.stderr, s.err
}

func TestCachedExecutor_CachesReadOnlyKubectlOnly(t *testing.T) {
	cache := NewExecCache(1024 * 1024)
	stub := &stubExecutor{stdout: `{"items":[]}`}
	exec := NewCachedExecutor(stub, cache, "ws/v1")

	// First kubectl get -> miss, second -> hit
	for i := 0; i < 2; i++ {
		out, _, err := exec.Exec([]string{"kubectl", "get", "pods", "-A", "-o", "json"}, []string{"KUBECONFIG=/root/.sim/admin.kubeconfig"})
		if err != nil || out != `{"items":[]}` {
			t.Fatalf("unexpected result: out=%q err=%v", out, err)
		}
	}
	if stub.calls != 1 {
		t.Fatalf("expected 1 underlying call for cached kubectl get, got %d", stub.calls)
	}

	// Non-read-only or watch commands must never be cached
	for _, cmd := range [][]string{
		{"kubectl", "delete", "pod", "foo"},
		{"kubectl", "get", "pods", "-w"},
		{"rm", "-rf", "/tmp/x"},
	} {
		_, _, _ = exec.Exec(cmd, nil)
		_, _, _ = exec.Exec(cmd, nil)
	}
	if stub.calls != 7 {
		t.Fatalf("expected non-cacheable commands to bypass cache, got %d calls", stub.calls)
	}

	// Failed read-only commands must not be cached
	stub.err = errors.New("not ready")
	_, _, _ = exec.Exec([]string{"kubectl", "get", "nodes", "-o", "json"}, nil)
	stub.err = nil
	_, _, err := exec.Exec([]string{"kubectl", "get", "nodes", "-o", "json"}, nil)
	if err != nil {
		t.Fatalf("expected retry after error to succeed, got %v", err)
	}
	if stub.calls != 9 {
		t.Fatalf("expected failed call not to be cached, got %d calls", stub.calls)
	}
}

func TestExecCache_LRUEvictionAndOversizedEntry(t *testing.T) {
	// Size of one entry with 200-byte payload is ~350 bytes; budget 800 bytes fits 2 entries.
	cache := NewExecCache(800)
	payload := strings.Repeat("a", 200)

	cache.Set("ws/v1", "k1", payload, "")
	cache.Set("ws/v1", "k2", payload, "")

	// Touch k1 so k2 becomes least recently used
	if _, _, ok := cache.Get("k1"); !ok {
		t.Fatal("expected k1 hit")
	}

	// Inserting k3 should evict k2 and keep k1 + k3
	cache.Set("ws/v1", "k3", payload, "")

	if _, _, ok := cache.Get("k2"); ok {
		t.Error("expected k2 to be evicted as LRU")
	}
	if _, _, ok := cache.Get("k1"); !ok {
		t.Error("expected k1 to remain in cache")
	}
	if _, _, ok := cache.Get("k3"); !ok {
		t.Error("expected k3 to remain in cache")
	}

	// Oversized entry (> maxBytes) must be skipped without evicting existing entries
	cache.Set("ws/v1", "huge", strings.Repeat("x", 1000), "")
	if _, _, ok := cache.Get("huge"); ok {
		t.Error("expected oversized entry not to be cached")
	}
	if _, _, ok := cache.Get("k1"); !ok {
		t.Error("oversized entry must not evict existing entries")
	}
	if stats := cache.Stats(); stats.SizeBytes > stats.MaxBytes || stats.Evictions == 0 {
		t.Fatalf("unexpected cache stats: %+v", stats)
	}
}

func TestExecCache_InvalidationAndDisabled(t *testing.T) {
	cache := NewExecCache(1024 * 1024)
	cache.Set("ws1/v1", "ws1/v1:k1", "out1", "")
	cache.Set("ws1/v2", "ws1/v2:k1", "out2", "")
	cache.Set("ws2/v1", "ws2/v1:k1", "out3", "")

	cache.InvalidateScope("ws1/v1")
	if _, _, ok := cache.Get("ws1/v1:k1"); ok {
		t.Error("expected ws1/v1 to be invalidated")
	}
	if _, _, ok := cache.Get("ws1/v2:k1"); !ok {
		t.Error("expected ws1/v2 to remain")
	}

	cache.InvalidatePrefix("ws1/")
	if _, _, ok := cache.Get("ws1/v2:k1"); ok {
		t.Error("expected ws1/v2 to be invalidated by workspace prefix")
	}
	if _, _, ok := cache.Get("ws2/v1:k1"); !ok {
		t.Error("expected ws2/v1 to remain")
	}

	cache.Clear()
	if stats := cache.Stats(); stats.Entries != 0 || stats.SizeBytes != 0 {
		t.Fatalf("expected empty cache after Clear, got %+v", stats)
	}

	disabled := NewExecCache(0)
	disabled.Set("ws/v1", "k", "v", "")
	if _, _, ok := disabled.Get("k"); ok {
		t.Error("disabled cache should not store entries")
	}
}

func TestCachedExecutor_TTL(t *testing.T) {
	cache := NewExecCache(1024 * 1024)
	stub := &stubExecutor{stdout: "first"}
	exec := NewCachedExecutor(stub, cache, "ws/v1")
	command := []string{"kubectl", "get", "pods"}
	key := buildExecCacheKey("ws/v1", command, nil)

	before := time.Now()
	if _, _, err := exec.Exec(command, nil); err != nil {
		t.Fatal(err)
	}
	after := time.Now()
	entry := cache.entries[key].Value.(*cacheEntry)
	if entry.expiresAt.Before(before.Add(30*time.Minute)) || entry.expiresAt.After(after.Add(30*time.Minute)) {
		t.Fatalf("unexpected expiry: %v", entry.expiresAt)
	}
	expiresAt := entry.expiresAt
	stub.stdout = "second"
	if got, _, err := exec.Exec(command, nil); err != nil || got != "first" {
		t.Fatalf("expected cached result, got %q, %v", got, err)
	}
	if !entry.expiresAt.Equal(expiresAt) {
		t.Fatal("reading an entry must not extend its TTL")
	}

	entry.expiresAt = time.Now().Add(-time.Second)
	if got, _, err := exec.Exec(command, nil); err != nil || got != "second" {
		t.Fatalf("expected fresh result after expiry, got %q, %v", got, err)
	}
	if stub.calls != 2 {
		t.Fatalf("expected two underlying executions, got %d", stub.calls)
	}
	if stats := cache.Stats(); stats.Hits != 1 || stats.Misses != 2 || stats.Entries != 1 {
		t.Fatalf("unexpected cache stats after expiry and refresh: %+v", stats)
	}
}

func TestExecCache_SetRenewsTTL(t *testing.T) {
	cache := NewExecCache(1024)
	cache.Set("ws/v1", "key", "old", "")
	entry := cache.entries["key"].Value.(*cacheEntry)
	entry.expiresAt = time.Now().Add(-time.Second)
	cache.Set("ws/v1", "key", "new", "")
	if got, _, ok := cache.Get("key"); !ok || got != "new" {
		t.Fatalf("expected updated entry to receive a fresh TTL, got %q, hit %v", got, ok)
	}
	cache.InvalidateScope("ws/v1")
	if stats := cache.Stats(); stats.Entries != 0 || stats.SizeBytes != 0 {
		t.Fatalf("expected invalidation to clear updated entry: %+v", stats)
	}

	cache.Set("ws/v1", "key", "value", "")
	cache.entries["key"].Value.(*cacheEntry).expiresAt = time.Now().Add(-time.Second)
	if _, _, ok := cache.Get("key"); ok {
		t.Fatal("expected expired entry to miss")
	}
	if stats := cache.Stats(); stats.Entries != 0 || stats.SizeBytes != 0 || stats.Misses != 1 {
		t.Fatalf("expected expired entry to be removed: %+v", stats)
	}
	if _, ok := cache.scopeKeys["ws/v1"]; ok {
		t.Fatal("expected expired entry's scope index to be removed")
	}
}

func TestWithContext_CancelsBeforeExec(t *testing.T) {
	inner := &stubExecutor{stdout: "ok"}
	cache := NewExecCache(1024 * 1024)
	cached := NewCachedExecutor(inner, cache, "ws/v1")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	bound := WithContext(ctx, cached)
	_, _, err := bound.Exec([]string{"kubectl", "get", "nodes"}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if inner.calls != 0 {
		t.Errorf("expected inner executor not to be called on canceled ctx, got %d calls", inner.calls)
	}
}

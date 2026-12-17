package executor

import (
	"context"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRedisExecCacheSharedInvalidationAndOutage(t *testing.T) {
	cacheServer, stateServer := miniredis.RunT(t), miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: cacheServer.Addr(), MaxRetries: -1})
	state := redis.NewClient(&redis.Options{Addr: stateServer.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = cache.Close(); _ = state.Close() })
	first := NewRedisExecCache(cache, state, "user-a", 1<<20)
	second := NewRedisExecCache(cache, state, "user-a", 1<<20)
	other := NewRedisExecCache(cache, state, "user-b", 1<<20)
	sourceA := &stubExecutor{stdout: "first"}
	sourceB := &stubExecutor{stdout: "second"}
	a := NewRedisCachedExecutor(sourceA, first, "workspace/v1")
	b := NewRedisCachedExecutor(sourceB, second, "workspace/v1")
	isolated := NewRedisCachedExecutor(sourceB, other, "workspace/v1")
	command := []string{"kubectl", "get", "pods"}
	if out, _, err := a.Exec(command, nil); err != nil || out != "first" {
		t.Fatalf("first query: %q, %v", out, err)
	}
	if out, _, err := b.Exec(command, nil); err != nil || out != "first" || sourceB.calls != 0 {
		t.Fatalf("shared cache: %q, %v, calls=%d", out, err, sourceB.calls)
	}
	if out, _, err := isolated.Exec(command, nil); err != nil || out != "second" {
		t.Fatalf("owner isolation: %q, %v", out, err)
	}
	if err := first.Invalidate(context.Background()); err != nil {
		t.Fatal(err)
	}
	if out, _, err := b.Exec(command, nil); err != nil || out != "second" {
		t.Fatalf("cross-Pod invalidation: %q, %v", out, err)
	}
	stateServer.FlushAll()
	sourceB.stdout = "after state restart"
	if out, _, err := b.Exec(command, nil); err != nil || out != "after state restart" {
		t.Fatalf("state restart reused old generation: %q, %v", out, err)
	}
	cacheServer.Close()
	sourceB.stdout = "uncached"
	if out, _, err := b.Exec(command, nil); err != nil || out != "uncached" {
		t.Fatalf("cache outage: %q, %v", out, err)
	}
}

func TestRedisExecCacheBypassesConcurrentMutations(t *testing.T) {
	cacheServer, stateServer := miniredis.RunT(t), miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: cacheServer.Addr()})
	state := redis.NewClient(&redis.Options{Addr: stateServer.Addr()})
	t.Cleanup(func() { _ = cache.Close(); _ = state.Close() })
	first := NewRedisExecCache(cache, state, "user-a", 1<<20)
	second := NewRedisExecCache(cache, state, "user-a", 1<<20)
	source := &stubExecutor{stdout: "before"}
	exec := NewRedisCachedExecutor(source, second, "workspace/v1")
	command := []string{"kubectl", "get", "pods"}
	query := func(want string) {
		t.Helper()
		if got, _, err := exec.Exec(command, nil); err != nil || got != want {
			t.Fatalf("query: got %q, want %q, err=%v", got, want, err)
		}
	}
	query("before")
	endFirst, err := first.BeginMutation(context.Background(), "workspace")
	if err != nil {
		t.Fatal(err)
	}
	endSecond, err := second.BeginMutation(context.Background(), "other-workspace")
	if err != nil {
		t.Fatal(err)
	}
	source.stdout = "during"
	query("during")
	endFirst()
	source.stdout = "still during"
	query("still during")
	endSecond()
	source.stdout = "after"
	query("after")
	source.stdout = "not queried"
	query("after")
}

func TestRedisExecCacheRecoversFailedMutationCleanup(t *testing.T) {
	cacheServer, stateServer := miniredis.RunT(t), miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: cacheServer.Addr(), MaxRetries: -1})
	state := redis.NewClient(&redis.Options{Addr: stateServer.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = cache.Close(); _ = state.Close() })
	shared := NewRedisExecCache(cache, state, "user-a", 1<<20)
	source := &stubExecutor{stdout: "before"}
	exec := NewRedisCachedExecutor(source, shared, "example/v1")
	command := []string{"kubectl", "get", "pods"}
	if _, _, err := exec.Exec(command, nil); err != nil {
		t.Fatal(err)
	}
	end, err := shared.BeginMutation(context.Background(), "example")
	if err != nil {
		t.Fatal(err)
	}
	stateServer.SetError("LOADING state unavailable")
	end()
	stateServer.SetError("")
	source.stdout = "uncached"
	if got, _, err := exec.Exec(command, nil); err != nil || got != "uncached" {
		t.Fatalf("failed cleanup must bypass cache: %q, %v", got, err)
	}
	recoverMutation, err := shared.BeginMutation(context.Background(), "example")
	if err != nil {
		t.Fatal(err)
	}
	recoverMutation()
	source.stdout = "recovered"
	if got, _, err := exec.Exec(command, nil); err != nil || got != "recovered" {
		t.Fatalf("recovered query: %q, %v", got, err)
	}
	source.stdout = "not queried"
	if got, _, err := exec.Exec(command, nil); err != nil || got != "recovered" {
		t.Fatalf("cache did not recover: %q, %v", got, err)
	}
}

type blockedExecutor struct {
	started chan struct{}
	release chan struct{}
}

func (e *blockedExecutor) Exec([]string, []string) (string, string, error) {
	close(e.started)
	<-e.release
	return "old", "", nil
}

func TestRedisExecCacheDoesNotPublishOldInFlightResult(t *testing.T) {
	cacheServer, stateServer := miniredis.RunT(t), miniredis.RunT(t)
	cache := redis.NewClient(&redis.Options{Addr: cacheServer.Addr()})
	state := redis.NewClient(&redis.Options{Addr: stateServer.Addr()})
	t.Cleanup(func() { _ = cache.Close(); _ = state.Close() })
	shared := NewRedisExecCache(cache, state, "user-a", 1<<20)
	blocked := &blockedExecutor{started: make(chan struct{}), release: make(chan struct{})}
	command := []string{"kubectl", "get", "pods"}
	done := make(chan error, 1)
	go func() {
		_, _, err := NewRedisCachedExecutor(blocked, shared, "example/v1").Exec(command, nil)
		done <- err
	}()
	<-blocked.started
	if err := shared.Invalidate(context.Background()); err != nil {
		t.Fatal(err)
	}

	close(blocked.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	fresh := &stubExecutor{stdout: "new"}
	out, _, err := NewRedisCachedExecutor(fresh, shared, "example/v1").Exec(command, nil)
	if err != nil || out != "new" || fresh.calls != 1 {
		t.Fatalf("stale in-flight result reused: %q, %v", out, err)
	}
}

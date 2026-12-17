package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestWorkspaceRedisLockCoordinatesScopedServices(t *testing.T) {
	server := miniredis.RunT(t)
	firstClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	secondClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		_ = firstClient.Close()
		_ = secondClient.Close()
	})
	first := (&Service{workspaceRedis: firstClient}).Scoped(nil, "", "user-a", false)
	second := (&Service{workspaceRedis: secondClient}).Scoped(nil, "", "user-a", false)
	other := (&Service{workspaceRedis: secondClient}).Scoped(nil, "", "user-b", false)

	unlock, err := first.LockWorkspace(context.Background(), "example")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := second.LockWorkspace(ctx, "example"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("same workspace lock: got %v, want deadline exceeded", err)
	}
	otherUnlock, err := other.LockWorkspace(context.Background(), "example")
	if err != nil {
		t.Fatalf("different owner: %v", err)
	}
	otherUnlock()
	unlock()

	unlock, err = second.LockWorkspace(context.Background(), "example")
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	unlock()
}

func TestWorkspaceRedisLockDoesNotReleaseNewOwner(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	unlockOld, err := lockWorkspaceRedis(context.Background(), client, "user-a", "example")
	if err != nil {
		t.Fatal(err)
	}
	server.FastForward(workspaceLockTTL)
	unlockNew, err := lockWorkspaceRedis(context.Background(), client, "user-a", "example")
	if err != nil {
		t.Fatal(err)
	}
	unlockOld()
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := lockWorkspaceRedis(ctx, client, "user-a", "example"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stale release deleted new lock: %v", err)
	}
	unlockNew()
}

func TestWorkspaceRedisLockFailsWhenUnavailable(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { _ = client.Close() })
	server.Close()
	if _, err := lockWorkspaceRedis(context.Background(), client, "user-a", "example"); err == nil {
		t.Fatal("expected unavailable Redis to reject lock")
	}
}

func TestUploadRedisLockCoordinatesOwners(t *testing.T) {
	server := miniredis.RunT(t)
	firstClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	secondClient := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		_ = firstClient.Close()
		_ = secondClient.Close()
	})
	first := &Service{workspaceRedis: firstClient, UserKey: "user-a"}
	second := &Service{workspaceRedis: secondClient, UserKey: "user-a"}
	other := &Service{workspaceRedis: secondClient, UserKey: "user-b"}

	unlock, err := first.LockUploads(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := second.LockUploads(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("same owner lock: got %v, want deadline exceeded", err)
	}
	otherUnlock, err := other.LockUploads(context.Background())
	if err != nil {
		t.Fatalf("different owner: %v", err)
	}
	otherUnlock()
	unlock()
	unlock, err = second.LockUploads(context.Background())
	if err != nil {
		t.Fatalf("lock after release: %v", err)
	}
	unlock()
}

func TestUploadImportRedisLockIsNonBlockingAndScoped(t *testing.T) {
	server := miniredis.RunT(t)
	clientA := redis.NewClient(&redis.Options{Addr: server.Addr()})
	clientB := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})
	first := &Service{workspaceRedis: clientA, UserKey: "user-a"}
	second := &Service{workspaceRedis: clientB, UserKey: "user-a"}
	unlock, acquired, err := first.TryLockUploadImport(context.Background(), "upload-a")
	if err != nil || !acquired {
		t.Fatalf("acquire import: %v", err)
	}
	if _, acquired, err := second.TryLockUploadImport(context.Background(), "upload-a"); err != nil || acquired {
		t.Fatalf("duplicate import acquired=%v err=%v", acquired, err)
	}
	otherUnlock, acquired, err := second.TryLockUploadImport(context.Background(), "upload-b")
	if err != nil || !acquired {
		t.Fatalf("different import: %v", err)
	}
	otherUnlock()
	unlock()
	unlock, acquired, err = second.TryLockUploadImport(context.Background(), "upload-a")
	if err != nil || !acquired {
		t.Fatalf("acquire after release: %v", err)
	}
	unlock()
}

func TestKubernetesRuntimeRequiresRedisStateAddress(t *testing.T) {
	t.Setenv("SIM_GUI_REDIS_STATE_ADDR", "")
	if _, err := NewWithRuntime(nil, t.TempDir(), "kubernetes"); err == nil || !strings.Contains(err.Error(), "SIM_GUI_REDIS_STATE_ADDR") {
		t.Fatalf("expected Redis state address error, got %v", err)
	}
}

func TestKubernetesRuntimeRequiresRedisCacheAddress(t *testing.T) {
	t.Setenv("SIM_GUI_REDIS_STATE_ADDR", "127.0.0.1:6379")
	t.Setenv("SIM_GUI_REDIS_CACHE_ADDR", "")
	if _, err := NewWithRuntime(nil, t.TempDir(), "kubernetes"); err == nil || !strings.Contains(err.Error(), "SIM_GUI_REDIS_CACHE_ADDR") {
		t.Fatalf("expected Redis cache address error, got %v", err)
	}
}

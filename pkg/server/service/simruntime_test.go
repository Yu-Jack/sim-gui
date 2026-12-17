package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/simruntime"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

type fakeSimulatorRuntime struct {
	startName, bundlePath, execName string
	startErr, readyErr, runningErr  error
	readyCalls, execCalls           int
	running                         bool
}

func (f *fakeSimulatorRuntime) Start(_ context.Context, name, bundle string) error {
	f.startName, f.bundlePath = name, bundle
	return f.startErr
}

func (f *fakeSimulatorRuntime) Running(context.Context, string) (bool, error) {
	return f.running, f.runningErr
}

func (f *fakeSimulatorRuntime) Stop(context.Context, string) error  { return nil }
func (f *fakeSimulatorRuntime) Clean(context.Context, string) error { return nil }
func (f *fakeSimulatorRuntime) Exec(_ context.Context, name string, _, _ []string) (string, string, error) {
	f.execName = name
	f.execCalls++
	return "result", "", nil
}
func (f *fakeSimulatorRuntime) ReadFile(context.Context, string, string) ([]byte, error) {
	return nil, errors.New("not implemented")
}
func (f *fakeSimulatorRuntime) Endpoint(context.Context, string) (string, string, error) {
	return "", "", errors.New("not implemented")
}
func (f *fakeSimulatorRuntime) WaitReady(context.Context, string) error {
	f.readyCalls++
	return f.readyErr
}

func simulatorTestService(t *testing.T, runtime *fakeSimulatorRuntime) *Service {
	t.Helper()
	st, err := jsonstore.NewJSONStore(filepath.Join(t.TempDir(), "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateWorkspace(model.Workspace{
		Name: "example",
		Versions: []model.Version{{
			ID: "v1", Type: model.VersionTypeSupportBundle, BundlePath: "/example/bundle.zip",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	return &Service{Store: st, Runtime: runtime}
}

func TestWorkspaceLockBypassesRedisExecutorCache(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	rt := &fakeSimulatorRuntime{}
	svc := simulatorTestService(t, rt)
	svc.workspaceRedis = client
	svc.redisExecCache = executor.NewRedisExecCache(client, client, "user-a", 1<<20)
	query := func() {
		t.Helper()
		exec, err := svc.GetExecutorContext(context.Background(), "example", "v1")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := exec.Exec([]string{"kubectl", "get", "pods"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	query()
	query()
	unlock, err := svc.LockWorkspace(context.Background(), "example")
	if err != nil {
		t.Fatal(err)
	}
	query()
	query()
	unlock()
	query()
	query()
	if rt.execCalls != 4 {
		t.Fatalf("workspace lock did not fence cache: calls=%d", rt.execCalls)
	}
}

func TestSimulatorRuntimeStartAndExecutor(t *testing.T) {
	rt := &fakeSimulatorRuntime{}
	svc := simulatorTestService(t, rt)
	if err := svc.StartVersionSimulator(context.Background(), "example", "v1", true); err != nil {
		t.Fatal(err)
	}
	if rt.startName != svc.InstanceName("example", "v1") || rt.bundlePath != "/example/bundle.zip" || rt.readyCalls != 1 {
		t.Fatalf("unexpected start: %+v", rt)
	}
	version, err := svc.GetVersion("example", "v1")
	if err != nil || !version.Ready {
		t.Fatalf("ready state not persisted: version=%+v err=%v", version, err)
	}
	exec, err := svc.GetExecutorContext(context.Background(), "example", "v1")
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := exec.Exec([]string{"kubectl", "get", "nodes"}, nil)
	if err != nil || out != "result" || rt.execName != svc.InstanceName("example", "v1") {
		t.Fatalf("unexpected execution: output=%q name=%q err=%v", out, rt.execName, err)
	}
}

func TestKubernetesSimulatorExecutorCacheAndInvalidation(t *testing.T) {
	rt := &fakeSimulatorRuntime{}
	svc := simulatorTestService(t, rt)
	svc.Kubernetes = &simruntime.Kubernetes{}
	svc.ExecCache = executor.NewExecCache(1024)

	exec, err := svc.GetExecutorContext(context.Background(), "example", "v1")
	if err != nil {
		t.Fatal(err)
	}
	command := []string{"kubectl", "get", "nodes"}
	for range 2 {
		if _, _, err := exec.Exec(command, nil); err != nil {
			t.Fatal(err)
		}
	}
	if rt.execCalls != 1 {
		t.Fatalf("expected cached Kubernetes simulator output, got %d runtime calls", rt.execCalls)
	}

	if err := svc.InvalidateVersionCache("example", "v1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := exec.Exec(command, nil); err != nil {
		t.Fatal(err)
	}
	if rt.execCalls != 2 {
		t.Fatalf("expected cache invalidation to execute again, got %d runtime calls", rt.execCalls)
	}
}

func TestRedisExecutorCacheSeparatesVersionLifecycle(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	rt := &fakeSimulatorRuntime{}
	svc := simulatorTestService(t, rt)
	svc.redisExecCache = executor.NewRedisExecCache(client, client, "user-a", 1<<20)
	command := []string{"kubectl", "get", "nodes"}
	query := func() {
		t.Helper()
		exec, err := svc.GetExecutorContext(context.Background(), "example", "v1")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := exec.Exec(command, nil); err != nil {
			t.Fatal(err)
		}
	}
	query()
	query()
	if err := svc.Store.MutateWorkspace("example", func(ws *model.Workspace) error {
		start := time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC)
		ws.Versions[0].StartTime = &start
		ws.Versions[0].StartPhase = "starting"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	query()
	if err := svc.Store.MutateWorkspace("example", func(ws *model.Workspace) error {
		ws.Versions[0].StartPhase = "ready"
		ws.Versions[0].Ready = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	query()
	if rt.execCalls != 3 {
		t.Fatalf("cached output crossed simulator lifecycle: calls=%d", rt.execCalls)
	}
}

func TestRuntimeClusterExecutorDoesNotUseSimulatorCache(t *testing.T) {
	svc := simulatorTestService(t, &fakeSimulatorRuntime{})
	svc.Kubernetes = &simruntime.Kubernetes{}
	svc.ExecCache = executor.NewExecCache(1024)
	command := []string{filepath.Join(t.TempDir(), "missing-command")}
	cacheKey := versionCacheScope("example", "runtime") + "\x00" + strings.Join(command, "\x1f") + "\x00"
	svc.ExecCache.Set(versionCacheScope("example", "runtime"), cacheKey, "cached output", "")
	if err := svc.Store.MutateWorkspace("example", func(ws *model.Workspace) error {
		ws.Versions = append(ws.Versions, model.Version{
			ID: "runtime", Type: model.VersionTypeRuntime, KubeconfigPath: filepath.Join(t.TempDir(), "kubeconfig"),
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	exec, err := svc.GetExecutorContext(context.Background(), "example", "runtime")
	if err != nil {
		t.Fatal(err)
	}
	out, _, err := exec.Exec(command, nil)
	if err == nil || out == "cached output" {
		t.Fatalf("runtime cluster unexpectedly used simulator cache: output=%q err=%v", out, err)
	}
	if stats := svc.ExecCache.Stats(); stats.Hits != 0 {
		t.Fatalf("runtime cluster unexpectedly hit simulator cache: %+v", stats)
	}
}

func TestInstanceNameSeparatesUsersAndComponents(t *testing.T) {
	first := &Service{UserKey: "github-101"}
	second := &Service{UserKey: "github-202"}
	names := map[string]bool{}
	for _, name := range []string{
		first.InstanceName("example", "v1"),
		second.InstanceName("example", "v1"),
		first.InstanceName("example-v1", "v2"),
		first.InstanceName("example", "v1-v2"),
		first.InstanceName(strings.Repeat("a", 200), "v1"),
	} {
		if names[name] || len(name) > 63 {
			t.Fatalf("duplicate or oversized instance name: %q", name)
		}
		names[name] = true
	}
	if first.InstanceName("example", "v1") != (&Service{UserKey: "github-101"}).InstanceName("example", "v1") {
		t.Fatal("instance name is not stable")
	}
}

func TestSimulatorRuntimeStartFailures(t *testing.T) {
	for _, tc := range []struct {
		name               string
		startErr, readyErr error
		want               string
	}{
		{name: "start", startErr: errors.New("start failed"), want: "start failed"},
		{name: "readiness", readyErr: errors.New("readiness failed"), want: "waiting for simulator ready: readiness failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := &fakeSimulatorRuntime{startErr: tc.startErr, readyErr: tc.readyErr}
			svc := simulatorTestService(t, rt)
			err := svc.StartVersionSimulator(context.Background(), "example", "v1", true)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got error %v, want %q", err, tc.want)
			}
			version, err := svc.GetVersion("example", "v1")
			if err != nil || version.Ready {
				t.Fatalf("failed start marked ready: version=%+v err=%v", version, err)
			}
		})
	}
}

func TestResourceHistoryReportsRuntimeStatusErrors(t *testing.T) {
	rt := &fakeSimulatorRuntime{runningErr: errors.New("runtime unavailable")}
	svc := simulatorTestService(t, rt)
	results, err := svc.CollectResourceHistory(context.Background(), "example", "nodes/example")
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].Status != "error" || results[0].Error != "runtime unavailable" {
		t.Fatalf("unexpected results: %+v", results)
	}
}

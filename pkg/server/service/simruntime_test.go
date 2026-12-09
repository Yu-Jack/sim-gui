package service

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

type fakeSimulatorRuntime struct {
	startName, bundlePath, execName string
	startErr, readyErr, runningErr  error
	readyCalls                      int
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

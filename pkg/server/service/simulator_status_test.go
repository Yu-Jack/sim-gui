package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type lifecycleRuntime struct {
	*fakeSimulatorRuntime
	mu       sync.Mutex
	running  bool
	started  chan struct{}
	release  chan struct{}
	ready    chan struct{}
	startErr error
}

func (r *lifecycleRuntime) Start(context.Context, string, string) error {
	close(r.started)
	<-r.release
	if r.startErr != nil {
		return r.startErr
	}
	r.mu.Lock()
	r.running = true
	r.mu.Unlock()
	return nil
}

func (r *lifecycleRuntime) Running(context.Context, string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running, nil
}

func (r *lifecycleRuntime) WaitReady(ctx context.Context, _ string) error {
	select {
	case <-r.ready:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestSimulatorStartupStateAndRecovery(t *testing.T) {
	svc := simulatorTestService(t, &fakeSimulatorRuntime{})
	rt := &lifecycleRuntime{
		fakeSimulatorRuntime: &fakeSimulatorRuntime{},
		started:              make(chan struct{}),
		release:              make(chan struct{}),
		ready:                make(chan struct{}),
	}
	svc.Runtime = rt
	result := make(chan error, 1)
	go func() { result <- svc.StartVersionSimulator(context.Background(), "example", "v1", false) }()
	<-rt.started
	status, err := svc.SimulatorStatus(context.Background(), "example", "v1")
	if err != nil || status.Phase != "starting" || !status.Active || status.Running {
		t.Fatalf("while start request is pending: %+v, %v", status, err)
	}
	close(rt.release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	status, err = svc.SimulatorStatus(context.Background(), "example", "v1")
	if err != nil || status.Phase != "initializing" || !status.Running {
		t.Fatalf("after start: %+v, %v", status, err)
	}

	// Age the persisted start without changing the generation used by the watcher.
	version, err := svc.GetVersion("example", "v1")
	if err != nil {
		t.Fatal(err)
	}
	started := *version.StartTime
	old := time.Now().Add(-31 * time.Minute).UTC()
	if err := svc.Store.MutateWorkspace("example", func(ws *model.Workspace) error {
		ws.Versions[0].StartTime = &old
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	status, err = svc.SimulatorStatus(context.Background(), "example", "v1")
	if err != nil || !status.SlowStartup || status.Phase != "initializing" || !status.Running {
		t.Fatalf("slow startup must remain active: %+v, %v", status, err)
	}
	close(rt.ready)
	deadline := time.Now().Add(2 * time.Second)
	for {
		status, err = svc.SimulatorStatus(context.Background(), "example", "v1")
		if err == nil && status.Ready {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("did not recover to ready: %+v, %v", status, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.Phase != "ready" || status.SlowStartup {
		t.Fatalf("recovered status: %+v", status)
	}
	if err := svc.ClearVersionStart("example", "v1"); err != nil {
		t.Fatal(err)
	}
	if err := svc.updateStart("example", "v1", started, "ready", true); !errors.Is(err, errStartSuperseded) {
		t.Fatalf("old monitor was not rejected: %v", err)
	}
}

func TestSimulatorStartFailureAndStatusError(t *testing.T) {
	rt := &fakeSimulatorRuntime{startErr: errors.New("start failed")}
	svc := simulatorTestService(t, rt)
	if err := svc.StartVersionSimulator(context.Background(), "example", "v1", false); err == nil {
		t.Fatal("expected start failure")
	}

	status, err := svc.SimulatorStatus(context.Background(), "example", "v1")
	if err != nil || status.Phase != "failed" || status.Active {
		t.Fatalf("failed start: %+v, %v", status, err)
	}
	rt.runningErr = errors.New("unavailable")
	if _, err := svc.SimulatorStatus(context.Background(), "example", "v1"); err == nil {
		t.Fatal("status failure was treated as stopped")
	}
}

func TestInterruptedStartCanBeRetried(t *testing.T) {
	svc := simulatorTestService(t, &fakeSimulatorRuntime{})
	rt := &lifecycleRuntime{
		fakeSimulatorRuntime: &fakeSimulatorRuntime{},
		started:              make(chan struct{}),
		release:              make(chan struct{}),
		ready:                make(chan struct{}),
	}
	svc.Runtime = rt
	old := time.Now().Add(-time.Hour).UTC()
	if err := svc.Store.MutateWorkspace("example", func(ws *model.Workspace) error {
		ws.Versions[0].StartTime = &old
		ws.Versions[0].StartPhase = "starting"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	status, err := svc.SimulatorStatus(context.Background(), "example", "v1")
	if err != nil || status.Phase != "unknown" || status.Active || !status.SlowStartup {
		t.Fatalf("interrupted start: %+v, %v", status, err)
	}
	result := make(chan error, 1)
	go func() { result <- svc.StartVersionSimulator(context.Background(), "example", "v1", false) }()
	<-rt.started
	status, err = svc.SimulatorStatus(context.Background(), "example", "v1")
	if err != nil || status.Phase != "starting" || !status.Active || status.SlowStartup {
		t.Fatalf("retry: %+v, %v", status, err)
	}
	close(rt.release)
	if err := <-result; err != nil {
		t.Fatal(err)
	}
	if err := svc.ClearVersionStart("example", "v1"); err != nil {
		t.Fatal(err)
	}
	close(rt.ready)
}

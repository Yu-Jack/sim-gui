package crdstore

import (
	"errors"
	"os"
	"sync/atomic"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
	k8stesting "k8s.io/client-go/testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func newClient() *fake.FakeDynamicClient {
	return fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{WorkspaceGVR: "WorkspaceList"})
}

func sample(name string) model.Workspace {
	return model.Workspace{
		Name: name, DisplayName: "Team A", CreatedAt: time.Date(2026, 1, 10, 8, 0, 0, 0, time.UTC),
		Versions: []model.Version{{ID: "v1", Name: "bundle", Type: model.VersionTypeSupportBundle, Path: "/data/x"}},
	}
}

func TestWorkspaceRoundTripAndIsolation(t *testing.T) {
	client := newClient()
	a := NewWorkspaces(client, "default", "user-a")
	b := NewWorkspaces(client, "default", "user-b")

	if err := a.CreateWorkspace(sample("web")); err != nil {
		t.Fatal(err)
	}
	if err := a.CreateWorkspace(sample("web")); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate create error = %v, want ErrExist", err)
	}
	if err := b.CreateWorkspace(sample("web")); err != nil {
		t.Fatalf("same name for another owner: %v", err)
	}

	got, err := a.GetWorkspace("web")
	if err != nil {
		t.Fatal(err)
	}
	if got.DisplayName != "Team A" || len(got.Versions) != 1 || got.Versions[0].Path != "/data/x" {
		t.Fatalf("unexpected workspace: %+v", got)
	}
	if _, err := a.GetWorkspace("missing"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing workspace error = %v", err)
	}
	list, err := a.ListWorkspaces()
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
}

func TestOwnerIsDecidedBySpecNotLabel(t *testing.T) {
	client := newClient()
	a := NewWorkspaces(client, "default", "user-a")
	if err := a.CreateWorkspace(sample("web")); err != nil {
		t.Fatal(err)
	}
	// An attacker's store addressing the same object name must not see it.
	intruder := NewWorkspaces(client, "default", "user-b")
	obj, err := a.resource().Get(t.Context(), workspaceObjectName("user-a", "web"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := intruder.fromObject(obj, "web"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("foreign owner read error = %v, want ErrNotExist", err)
	}
}

func TestMutateRetriesConflictAndKeepsName(t *testing.T) {
	client := newClient()
	s := NewWorkspaces(client, "default", "user-a")
	if err := s.CreateWorkspace(sample("web")); err != nil {
		t.Fatal(err)
	}
	var conflicts atomic.Int32
	client.PrependReactor("update", "workspaces", func(k8stesting.Action) (bool, runtime.Object, error) {
		if conflicts.Add(1) == 1 {
			return true, nil, apierrors.NewConflict(schema.GroupResource{Resource: "workspaces"}, "x", errors.New("stale"))
		}
		return false, nil, nil
	})
	calls := 0
	err := s.MutateWorkspace("web", func(ws *model.Workspace) error {
		calls++
		ws.Name = "renamed"
		ws.Versions[0].Ready = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("mutation ran %d times, want 2", calls)
	}
	got, err := s.GetWorkspace("web")
	if err != nil || got.Name != "web" || !got.Versions[0].Ready {
		t.Fatalf("workspace after mutate = %+v, %v", got, err)
	}
}

func TestMutateErrorDoesNotPersist(t *testing.T) {
	client := newClient()
	s := NewWorkspaces(client, "default", "user-a")
	if err := s.CreateWorkspace(sample("web")); err != nil {
		t.Fatal(err)
	}
	want := errors.New("rejected")
	if err := s.MutateWorkspace("web", func(ws *model.Workspace) error {
		ws.DisplayName = "changed"
		return want
	}); !errors.Is(err, want) {
		t.Fatalf("mutate error = %v, want %v", err, want)
	}
	if got, _ := s.GetWorkspace("web"); got.DisplayName != "Team A" {
		t.Fatalf("failed mutation persisted: %+v", got)
	}
	if err := s.MutateWorkspace("missing", func(*model.Workspace) error { return nil }); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing mutate error = %v", err)
	}
}

func TestDeleteWorkspace(t *testing.T) {
	client := newClient()
	s := NewWorkspaces(client, "default", "user-a")
	if err := s.CreateWorkspace(sample("web")); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace("web"); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkspace("web"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("second delete error = %v", err)
	}
}

func TestVersionTimesKeepNanoseconds(t *testing.T) {
	s := NewWorkspaces(newClient(), "default", "user-a")
	started := time.Date(2026, 1, 10, 8, 0, 0, 123456789, time.UTC)
	ws := sample("web")
	ws.Versions[0].CreatedAt = started.Add(-time.Hour)
	ws.Versions[0].StartTime = &started
	if err := s.CreateWorkspace(ws); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetWorkspace("web")
	if err != nil {
		t.Fatal(err)
	}
	// Start tokens are compared with Equal, so sub-second precision must survive.
	if got.Versions[0].StartTime == nil || !got.Versions[0].StartTime.Equal(started) {
		t.Fatalf("start time = %v, want %v", got.Versions[0].StartTime, started)
	}
	if !got.Versions[0].CreatedAt.Equal(started.Add(-time.Hour)) {
		t.Fatalf("created at = %v", got.Versions[0].CreatedAt)
	}
}

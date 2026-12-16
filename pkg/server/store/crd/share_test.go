package crdstore

import (
	"errors"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"

	"github.com/Yu-Jack/sim-gui/pkg/server/sharing"
)

func newShareClient() *fake.FakeDynamicClient {
	return fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{ShareGVR: "WorkspaceShareList"})
}

func TestShareLifecycle(t *testing.T) {
	s := NewShares(newShareClient(), "default")
	if _, err := s.Add("github-1", "web", "github-2"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("github-1", "web", "github-2"); !errors.Is(err, sharing.ErrAlreadyShared) {
		t.Fatalf("duplicate add error = %v, want ErrAlreadyShared", err)
	}
	if _, err := s.Add("github-1", "web", "github-3"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("github-1", "db", "github-2"); err != nil {
		t.Fatal(err)
	}

	if ok, err := s.HasAccess("github-1", "web", "github-2"); err != nil || !ok {
		t.Fatalf("recipient access = %v, %v", ok, err)
	}
	if ok, _ := s.HasAccess("github-2", "web", "github-1"); ok {
		t.Fatal("grant is not symmetric")
	}
	grants, err := s.ListForWorkspace("github-1", "web")
	if err != nil || len(grants) != 2 {
		t.Fatalf("workspace grants = %v, %v", grants, err)
	}
	received, err := s.ListForRecipient("github-2")
	if err != nil || len(received) != 2 {
		t.Fatalf("recipient grants = %v, %v", received, err)
	}

	if removed, err := s.Revoke("github-1", "web", "github-3"); err != nil || !removed {
		t.Fatalf("revoke = %v, %v", removed, err)
	}
	if removed, err := s.Revoke("github-1", "web", "github-3"); err != nil || removed {
		t.Fatalf("second revoke = %v, %v", removed, err)
	}
	if err := s.RevokeWorkspace("github-1", "web"); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.HasAccess("github-1", "web", "github-2"); ok {
		t.Fatal("access survived workspace revocation")
	}
	if ok, _ := s.HasAccess("github-1", "db", "github-2"); !ok {
		t.Fatal("revoking one workspace removed another workspace's grant")
	}
}

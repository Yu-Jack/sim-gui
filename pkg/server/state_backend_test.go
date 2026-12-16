package server

import (
	"os"
	"path/filepath"
	"testing"

	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	crdstore "github.com/Yu-Jack/sim-gui/pkg/server/store/crd"
)

func TestStateBackendSelection(t *testing.T) {
	t.Setenv("SIM_GUI_STATE_BACKEND", "crd")
	if _, err := newStateBackend(t.TempDir(), "docker"); err == nil {
		t.Fatal("crd backend accepted the docker runtime")
	}
	t.Setenv("SIM_GUI_STATE_BACKEND", "etcd")
	if _, err := newStateBackend(t.TempDir(), "kubernetes"); err == nil {
		t.Fatal("unknown backend accepted")
	}
	t.Setenv("SIM_GUI_STATE_BACKEND", "")
	backend, err := newStateBackend(t.TempDir(), "docker")
	if err != nil || backend.openStore != nil {
		t.Fatalf("default backend = %+v, %v; want JSON", backend, err)
	}
}

func TestCRDStateBackendCreatesUserDirectoryAndStoresWorkspaces(t *testing.T) {
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{crdstore.WorkspaceGVR: "WorkspaceList"})
	root := t.TempDir()
	backend := newCRDStateBackend(root, client, "default")

	st, err := backend.openStore("github-1")
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(root, "users", "github-1")); err != nil || !info.IsDir() {
		t.Fatalf("user directory not created: %v", err)
	}
	if err := st.CreateWorkspace(model.Workspace{Name: "web", DisplayName: "web"}); err != nil {
		t.Fatal(err)
	}
	list, err := backend.workspaces("github-1")
	if err != nil || len(list) != 1 || list[0].Name != "web" {
		t.Fatalf("workspaces = %v, %v", list, err)
	}
	if other, err := backend.workspaces("github-2"); err != nil || len(other) != 0 {
		t.Fatalf("other user's workspaces = %v, %v", other, err)
	}
}

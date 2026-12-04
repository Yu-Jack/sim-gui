package version

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

type testRuntime struct {
	cleanErr error
}

func (*testRuntime) Start(context.Context, string, string) error { return nil }
func (*testRuntime) Running(context.Context, string) (bool, error) {
	return false, nil
}
func (*testRuntime) Stop(context.Context, string) error    { return nil }
func (r *testRuntime) Clean(context.Context, string) error { return r.cleanErr }
func (*testRuntime) Exec(context.Context, string, []string, []string) (string, string, error) {
	return "", "", nil
}
func (*testRuntime) ReadFile(context.Context, string, string) ([]byte, error) { return nil, nil }
func (*testRuntime) Endpoint(context.Context, string) (string, string, error) { return "", "", nil }
func (*testRuntime) WaitReady(context.Context, string) error                  { return nil }

func TestDeleteVersionRetainsDataWhenRuntimeCleanupFails(t *testing.T) {
	dataDir := t.TempDir()
	st, err := jsonstore.NewJSONStore(filepath.Join(dataDir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CreateWorkspace(model.Workspace{
		Name:     "example",
		Versions: []model.Version{{ID: "v1", Type: model.VersionTypeSupportBundle}},
	}); err != nil {
		t.Fatal(err)
	}
	versionDir := filepath.Join(dataDir, "workspaces", "example", "v1")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(&service.Service{Store: st, DataDir: dataDir, Runtime: &testRuntime{cleanErr: errors.New("cleanup failed")}})
	req := httptest.NewRequest(http.MethodDelete, "/", nil)
	req.SetPathValue("name", "example")
	req.SetPathValue("versionID", "v1")
	res := httptest.NewRecorder()
	h.handleDeleteVersion(res, req)
	if res.Code != http.StatusInternalServerError {
		t.Fatalf("got status %d, want 500", res.Code)
	}
	if _, err := os.Stat(versionDir); err != nil {
		t.Fatalf("version data was removed: %v", err)
	}
	ws, err := st.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 {
		t.Fatalf("version record was removed: workspace=%+v err=%v", ws, err)
	}
}

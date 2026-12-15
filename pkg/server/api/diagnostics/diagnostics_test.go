package diagnostics

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

type stubStore struct {
	workspaces []model.Workspace
}

func (s *stubStore) ListWorkspaces() ([]model.Workspace, error)                     { return s.workspaces, nil }
func (s *stubStore) GetWorkspace(_ string) (*model.Workspace, error)                { return &s.workspaces[0], nil }
func (s *stubStore) CreateWorkspace(_ model.Workspace) error                        { return nil }
func (s *stubStore) MutateWorkspace(_ string, _ func(*model.Workspace) error) error { return nil }
func (s *stubStore) DeleteWorkspace(_ string) error                                 { return nil }

func TestHandleGetDiagnosticsOverviewCompare(t *testing.T) {
	h := NewHandler(&service.Service{
		Store: &stubStore{
			workspaces: []model.Workspace{{
				Name: "example",
				Versions: []model.Version{
					{ID: "v1", Type: model.VersionTypeSupportBundle},
					{ID: "v2", Type: model.VersionTypeSupportBundle},
				},
			}},
		},
	})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	req := httptest.NewRequest(http.MethodGet,
		"/api/workspaces/example/diagnostics/overview/compare?versionIDs=v1&versionIDs=v2", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/markdown") {
		t.Errorf("expected Markdown content type, got %q", rec.Header().Get("Content-Type"))
	}
	for _, expected := range []string{
		"# Overview Comparison: `example` (v1 → v2)",
		"### `v1` → `v2`",
		"- **Cannot compare (1)**",
	} {
		if !strings.Contains(rec.Body.String(), expected) {
			t.Errorf("expected response to contain %q, got:\n%s", expected, rec.Body.String())
		}
	}
}

func TestHandleGetDiagnosticsOverviewCompareRequiresDistinctVersions(t *testing.T) {
	h := NewHandler(&service.Service{})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)

	for _, query := range []string{"", "?versionIDs=v1", "?versionIDs=v1&versionIDs=v1"} {
		req := httptest.NewRequest(http.MethodGet,
			"/api/workspaces/example/diagnostics/overview/compare"+query, nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("query %q: expected 400 Bad Request, got %d: %s", query, rec.Code, rec.Body.String())
		}
	}
}

func TestHandleGetDiagnosticsLogContent_JSONAndMarkdown(t *testing.T) {
	tmpDir := t.TempDir()
	logDir := filepath.Join(tmpDir, "supportbundle_api", "nodes", "node-1", "logs")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(logDir, "kubelet.log"), []byte("a\nb\nc\nd\ne\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := NewHandler(&service.Service{
		Store: &stubStore{
			workspaces: []model.Workspace{
				{
					Name: "ws",
					Versions: []model.Version{
						{ID: "v1", Type: model.VersionTypeSupportBundle, Path: tmpDir},
					},
				},
			},
		},
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/logs/content", h.handleGetDiagnosticsLogContent)

	// JSON range response
	req := httptest.NewRequest(http.MethodGet, "/api/workspaces/ws/versions/v1/diagnostics/logs/content?path=nodes/node-1/logs/kubelet.log&aroundLine=3&contextLines=1", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"startLine":2`) || !strings.Contains(rec.Body.String(), `"endLine":4`) {
		t.Errorf("unexpected JSON log content response: %s", rec.Body.String())
	}

	// Markdown response
	mdReq := httptest.NewRequest(http.MethodGet, "/api/workspaces/ws/versions/v1/diagnostics/logs/content?path=nodes/node-1/logs/kubelet.log&startLine=2&endLine=3&format=markdown", nil)
	mdRec := httptest.NewRecorder()
	mux.ServeHTTP(mdRec, mdReq)
	if mdRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for markdown, got %d: %s", mdRec.Code, mdRec.Body.String())
	}
	if !strings.Contains(mdRec.Body.String(), "# Log Content:") || !strings.Contains(mdRec.Body.String(), "Lines**: 2–3 of 5") {
		t.Errorf("unexpected markdown log content response: %s", mdRec.Body.String())
	}
}

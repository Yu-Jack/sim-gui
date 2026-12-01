package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

type stubStore struct {
	workspaces []model.Workspace
}

func (s *stubStore) ListWorkspaces() ([]model.Workspace, error)      { return s.workspaces, nil }
func (s *stubStore) GetWorkspace(name string) (*model.Workspace, error) { return &s.workspaces[0], nil }
func (s *stubStore) CreateWorkspace(_ model.Workspace) error         { return nil }
func (s *stubStore) UpdateWorkspace(_ model.Workspace) error         { return nil }
func (s *stubStore) DeleteWorkspace(_ string) error                  { return nil }

func TestMCPHandler_ListToolsAndCallListWorkspaces(t *testing.T) {
	srv := &Server{
		store: &stubStore{
			workspaces: []model.Workspace{
				{
					Name:        "sample-ws",
					DisplayName: "Sample Workspace",
					Versions: []model.Version{
						{ID: "v1", Name: "bundle.zip", Type: model.VersionTypeSupportBundle, Ready: true},
					},
				},
			},
		},
	}

	handler := srv.newMCPHandler()

	// 1. Call tools/list
	listReqBody := `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(listReqBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for tools/list, got %d: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	expectedTools := []string{
		"sim_list_workspaces",
		"sim_list_vms",
		"sim_diagnostics_overview",
		"sim_diagnostics_vm",
		"sim_diagnostics_storage",
		"sim_diagnostics_upgrade",
		"sim_diagnostics_network",
		"sim_diagnostics_drain",
		"sim_diagnostics_logs",
		"sim_get_kubeconfig",
		"sim_resource_history",
		"sim_live_migration_check",
		"sim_list_resources",
		"sim_read_log_tail",
	}
	for _, tool := range expectedTools {
		if !strings.Contains(body, tool) {
			t.Errorf("expected tools/list response to contain %q, got: %s", tool, body)
		}
	}

	// 2. Call tools/call -> sim_list_workspaces
	callPayload, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      2,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      "sim_list_workspaces",
			"arguments": map[string]any{},
		},
	})
	callReq := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(callPayload))
	callReq.Header.Set("Content-Type", "application/json")
	callReq.Header.Set("Accept", "application/json, text/event-stream")
	callRec := httptest.NewRecorder()
	handler.ServeHTTP(callRec, callReq)

	if callRec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for tools/call, got %d: %s", callRec.Code, callRec.Body.String())
	}
	if !strings.Contains(callRec.Body.String(), "sample-ws") {
		t.Errorf("expected sim_list_workspaces response to include sample-ws, got: %s", callRec.Body.String())
	}
	if !strings.Contains(callRec.Body.String(), "running=false") {
		t.Errorf("expected sim_list_workspaces response to include running status, got: %s", callRec.Body.String())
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

	srv := &Server{
		store: &stubStore{
			workspaces: []model.Workspace{
				{
					Name: "ws",
					Versions: []model.Version{
						{ID: "v1", Type: model.VersionTypeSupportBundle, Path: tmpDir},
					},
				},
			},
		},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/workspaces/{name}/versions/{versionID}/diagnostics/logs/content", srv.handleGetDiagnosticsLogContent)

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

func TestFormatResourceHistoryMarkdown_StripsNoiseAndDeduplicates(t *testing.T) {
	v1YAML := "apiVersion: kubevirt.io/v1\nkind: VirtualMachine\nmetadata:\n  name: vm-1\n  resourceVersion: \"100\"\n  managedFields:\n    - manager: kubevirt\nspec:\n  runStrategy: RerunOnFailure\n"
	v2YAML := "apiVersion: kubevirt.io/v1\nkind: VirtualMachine\nmetadata:\n  name: vm-1\n  resourceVersion: \"101\"\n  managedFields:\n    - manager: kubevirt\nspec:\n  runStrategy: RerunOnFailure\n"
	v3YAML := "apiVersion: kubevirt.io/v1\nkind: VirtualMachine\nmetadata:\n  name: vm-1\n  resourceVersion: \"102\"\nspec:\n  runStrategy: Halted\n"

	md := formatResourceHistoryMarkdown("sample-ws", "default/virtualmachine/vm-1", "spec", true, []ResourceVersionResult{
		{VersionID: "v1", Status: "found", Content: v1YAML},
		{VersionID: "v2", Status: "found", Content: v2YAML},
		{VersionID: "v3", Status: "found", Content: v3YAML},
	})

	if !strings.Contains(md, "identical to `v1`") {
		t.Errorf("expected v2 spec to be marked identical to v1, got:\n%s", md)
	}
	if !strings.Contains(md, "**CHANGED** compared to `v2`") {
		t.Errorf("expected v3 spec to be marked CHANGED compared to v2, got:\n%s", md)
	}
	if !strings.Contains(md, "- runStrategy: RerunOnFailure") || !strings.Contains(md, "+ runStrategy: Halted") {
		t.Errorf("expected unified diff lines in diffOnly output, got:\n%s", md)
	}
	if strings.Contains(md, "```yaml") {
		t.Errorf("expected diffOnly=true to omit full yaml blocks, got:\n%s", md)
	}
}

package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
}

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

type stubBackend struct {
	workspaces []model.Workspace
	dataDir    string
}

func (b *stubBackend) ListWorkspaces() ([]model.Workspace, error) { return b.workspaces, nil }
func (b *stubBackend) GetDataDir() string                         { return b.dataDir }
func (b *stubBackend) GetVersion(wsName, verID string) (*model.Version, error) {
	for _, ws := range b.workspaces {
		if ws.Name == wsName {
			for i := range ws.Versions {
				if ws.Versions[i].ID == verID {
					return &ws.Versions[i], nil
				}
			}
		}
	}
	return nil, fmt.Errorf("version %s not found in workspace %s", verID, wsName)
}
func (b *stubBackend) IsVersionRunning(_ string, _ model.Version) bool { return false }
func (b *stubBackend) GetExecutorContext(_ context.Context, _, _ string) (executor.Executor, error) {
	return nil, fmt.Errorf("not implemented")
}
func (b *stubBackend) GetCodeServerExecutorContext(_ context.Context) executor.Executor { return nil }
func (b *stubBackend) InvalidateVersionCache(_, _ string)                               {}
func (b *stubBackend) BuildWorkspaceKubeconfig(_, _ string) ([]byte, []string, error) {
	return nil, nil, fmt.Errorf("not implemented")
}
func (b *stubBackend) CollectResourceHistory(_ context.Context, _, _ string) ([]service.ResourceVersionResult, error) {
	return nil, fmt.Errorf("not implemented")
}
func (b *stubBackend) GetVMPods(_ context.Context, _, _, _, vmName string) service.VirtualMachinePodsResult {
	return service.VirtualMachinePodsResult{VMName: vmName, Error: "not implemented"}
}

func (b *stubBackend) CheckLiveMigration(_ context.Context, _, _, _, _ string) service.LiveMigrationCheckResult {
	return service.LiveMigrationCheckResult{Error: "not implemented"}
}
func (b *stubBackend) GetResources(_ context.Context, _, _ string, _ service.GetResourcesRequest) (*service.GetResourcesResult, error) {
	return nil, fmt.Errorf("not implemented")
}
func (b *stubBackend) ImportBundles(_ context.Context, _ service.ImportBundlesRequest) (*service.ImportBundlesResult, error) {
	return nil, fmt.Errorf("not implemented")
}
func (b *stubBackend) StartVersionSimulator(_ context.Context, _, _ string, _ bool) error {
	return fmt.Errorf("not implemented")
}

// Compile-time check that *api.Server satisfies Backend.
var _ Backend = (*service.Service)(nil)

func TestMCPHandler_ListToolsAndCallListWorkspaces(t *testing.T) {
	handler := NewHandler(&stubBackend{
		workspaces: []model.Workspace{
			{
				Name:        "sample-ws",
				DisplayName: "Sample Workspace",
				Versions: []model.Version{
					{ID: "v1", Name: "bundle.zip", Type: model.VersionTypeSupportBundle, Ready: true},
				},
			},
		},
	})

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
		"sim_import_bundles",
		"sim_start_version",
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
		"sim_get",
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

func TestFormatResourceHistoryMarkdown_StripsNoiseAndDeduplicates(t *testing.T) {
	v1YAML := "apiVersion: kubevirt.io/v1\nkind: VirtualMachine\nmetadata:\n  name: vm-1\n  resourceVersion: \"100\"\n  managedFields:\n    - manager: kubevirt\nspec:\n  runStrategy: RerunOnFailure\n"
	v2YAML := "apiVersion: kubevirt.io/v1\nkind: VirtualMachine\nmetadata:\n  name: vm-1\n  resourceVersion: \"101\"\n  managedFields:\n    - manager: kubevirt\nspec:\n  runStrategy: RerunOnFailure\n"
	v3YAML := "apiVersion: kubevirt.io/v1\nkind: VirtualMachine\nmetadata:\n  name: vm-1\n  resourceVersion: \"102\"\nspec:\n  runStrategy: Halted\n"

	md := formatResourceHistoryMarkdown("sample-ws", "default/virtualmachine/vm-1", "spec", true, []service.ResourceVersionResult{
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

func TestFormatGetResourcesMarkdown_LabelPrefixGroupsCommonLabels(t *testing.T) {
	req := service.GetResourcesRequest{ResourceType: "nodes", LabelPrefix: "cpu-model.node.kubevirt.io/"}
	res := &service.GetResourcesResult{
		Command: "kubectl get -A -o json -- nodes",
		Labels: []service.ResourceLabels{
			{Name: "n1", Labels: map[string]string{"cpu-model.node.kubevirt.io/Broadwell": "true", "cpu-model.node.kubevirt.io/Cascadelake-Server": "true"}},
			{Name: "n2", Labels: map[string]string{"cpu-model.node.kubevirt.io/Broadwell": "true"}},
		},
	}
	md := formatGetResourcesMarkdown("ws", "v1", req, res)
	for _, needle := range []string{
		"## Common to all 2 objects (1 labels)",
		"- `cpu-model.node.kubevirt.io/Broadwell=true`",
		"### `n1` (2 matching labels, 1 not common)",
		"- `cpu-model.node.kubevirt.io/Cascadelake-Server=true`",
		"### `n2` (1 matching labels, 0 not common)\n\n_None._",
	} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q, got:\n%s", needle, md)
		}
	}
	if strings.Count(md, "Broadwell=true") != 1 {
		t.Errorf("expected common label to be listed once, got:\n%s", md)
	}
}

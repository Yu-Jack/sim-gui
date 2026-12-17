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
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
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
func (b *stubBackend) CodeServerPath(workspace, version string) string {
	return "/home/coder/project/local/" + workspace + "/" + version
}
func (b *stubBackend) InvalidateVersionCache(_, _ string) error { return nil }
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
		"sim_diagnostics_overview_compare",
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

func TestImportToolRequiresExistingWorkspace(t *testing.T) {
	server := NewServer(&stubBackend{workspaces: []model.Workspace{{Name: "example"}}})
	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	serverSession, err := server.Connect(t.Context(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for _, args := range []map[string]any{
		{"paths": []string{"example.zip"}},
		{"paths": []string{"example.zip"}, "workspace": ""},
		{"paths": []string{"example.zip"}, "workspace": "missing"},
	} {
		result, err := session.CallTool(t.Context(), &sdkmcp.CallToolParams{Name: "sim_import_bundles", Arguments: args})
		if err != nil || !result.IsError {
			t.Fatalf("expected workspace error for %v: %+v, %v", args, result, err)
		}
	}
}

func TestChatToolPolicy(t *testing.T) {
	server, policy := NewServerWithChatTools(&stubBackend{})
	serverTransport, clientTransport := sdkmcp.NewInMemoryTransports()
	serverSession, err := server.Connect(t.Context(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client, err := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil).Connect(t.Context(), clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	result, err := client.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]bool{
		"sim_list_workspaces":              true,
		"sim_list_vms":                     true,
		"sim_diagnostics_overview":         true,
		"sim_diagnostics_overview_compare": true,
		"sim_diagnostics_vm":               true,
		"sim_diagnostics_storage":          true,
		"sim_diagnostics_upgrade":          true,
		"sim_diagnostics_network":          true,
		"sim_diagnostics_drain":            true,
		"sim_live_migration_check":         true,
		"sim_list_resources":               true,
		"sim_get":                          true,
		"sim_resource_history":             true,
		"sim_diagnostics_logs":             true,
		"sim_read_log_tail":                true,
	}
	for _, tool := range result.Tools {
		if got := policy.Allows(tool.Name); got != want[tool.Name] {
			t.Errorf("chat permission for %s: got %t, want %t", tool.Name, got, want[tool.Name])
		}
	}
	if policy.Allows("unknown") {
		t.Fatal("unknown tool must not be allowed")
	}
	selected, err := policy.Select(result.Tools)
	if err != nil || len(selected) != len(want) {
		t.Fatalf("select chat tools: got %d tools, error %v", len(selected), err)
	}
	for _, tool := range selected {
		if !want[tool.Name] {
			t.Errorf("unexpected chat tool %s", tool.Name)
		}
	}

	t.Run("missing", func(t *testing.T) {
		incomplete := make([]*sdkmcp.Tool, 0, len(result.Tools))
		for _, tool := range result.Tools {
			if tool.Name != selected[0].Name {
				incomplete = append(incomplete, tool)
			}
		}
		if _, err := policy.Select(incomplete); err == nil {
			t.Fatal("missing chat tool must be rejected")
		}
	})
	t.Run("duplicate does not replace missing tool", func(t *testing.T) {
		incomplete := make([]*sdkmcp.Tool, 0, len(result.Tools))
		for _, tool := range result.Tools {
			if tool.Name != selected[0].Name {
				incomplete = append(incomplete, tool)
			}
		}
		incomplete = append(incomplete, selected[1])
		if _, err := policy.Select(incomplete); err == nil {
			t.Fatal("duplicate chat tool must be rejected")
		}
	})
	t.Run("empty policy", func(t *testing.T) {
		if _, err := (ChatToolPolicy{}).Select(result.Tools); err == nil {
			t.Fatal("empty chat policy must be rejected")
		}
	})
	t.Run("nil tool", func(t *testing.T) {
		if _, err := policy.Select(append(selected, nil)); err == nil {
			t.Fatal("nil tool must be rejected")
		}
	})
}

func TestDuplicateToolRegistrationRejected(t *testing.T) {
	registry := &toolRegistry{
		server:    sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil),
		names:     make(map[string]struct{}),
		chatTools: ChatToolPolicy{names: make(map[string]struct{})},
	}
	handler := func(context.Context, *sdkmcp.CallToolRequest, emptyInput) (*sdkmcp.CallToolResult, any, error) {
		return nil, nil, nil
	}
	addTool(registry, true, &sdkmcp.Tool{Name: "example"}, handler)
	defer func() {
		if recover() == nil {
			t.Fatal("duplicate MCP tool registration must fail")
		}
	}()
	addTool(registry, false, &sdkmcp.Tool{Name: "example"}, handler)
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

func TestFormatResourceLabelHistoryMarkdown_ListsOnlyLabelChanges(t *testing.T) {
	prefixes := []string{"cpu-model.node.kubevirt.io/", "cpu-feature.node.kubevirt.io/"}
	v1 := map[string]string{
		"cpu-model.node.kubevirt.io/Skylake-Server":     "true",
		"cpu-model.node.kubevirt.io/Cascadelake-Server": "true",
		"cpu-feature.node.kubevirt.io/hle":              "true",
		"cpu-feature.node.kubevirt.io/rtm":              "true",
		"kubevirt.io/schedulable":                       "true",
		"example.io/kernel":                             "5.14",
	}
	v3 := map[string]string{
		"cpu-model.node.kubevirt.io/Skylake-Server":     "true",
		"cpu-model.node.kubevirt.io/Cascadelake-Server": "false",
		"cpu-feature.node.kubevirt.io/avx512":           "true",
		"kubevirt.io/schedulable":                       "false",
		"example.io/kernel":                             "6.4",
	}
	md := formatResourceLabelHistoryMarkdown("ws", "node/node-1", prefixes, []service.ResourceVersionResult{
		{VersionID: "v1", Status: "found", Labels: v1},
		{VersionID: "v2", Status: "found", Labels: v1},
		{VersionID: "v3", Status: "found", Labels: v3},
		{VersionID: "v4", Status: "stopped", Error: "Container not running"},
	})

	for _, needle := range []string{
		"- **`v1`**: 4 matching labels (baseline)",
		"- **`v2`**: 4 matching labels, identical to `v1`",
		"- **`v3`**: 3 matching labels, **CHANGED** vs `v2` (+1 added, -2 removed, ~1 changed)",
		"- **`v4`**: stopped (Container not running)",
		"## `v2` → `v3`",
		"- Changed (1): `Cascadelake-Server`: `true` → `false`",
		"- Removed (2): `hle`, `rtm`",
		"- Added (1): `avx512`",
	} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q, got:\n%s", needle, md)
		}
	}
	for _, unwanted := range []string{"schedulable", "kernel", "```yaml"} {
		if strings.Contains(md, unwanted) {
			t.Errorf("labels outside the prefixes and YAML must be omitted (%q), got:\n%s", unwanted, md)
		}
	}
}

// Every tool description starts with a layer tag so models follow the
// Setup -> Triage -> Diagnose -> Drill-down funnel, and write tools say so.
func TestMCPHandler_ToolDescriptionsDeclareLayer(t *testing.T) {
	handler := NewHandler(&stubBackend{})
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewBufferString(`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	body := rec.Body.String()
	start, end := strings.Index(body, "{"), strings.LastIndex(body, "}")
	if start < 0 || end < start {
		t.Fatalf("unexpected tools/list response: %s", body)
	}
	var resp struct {
		Result struct {
			Tools []struct {
				Name        string `json:"name"`
				Description string `json:"description"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(body[start:end+1]), &resp); err != nil {
		t.Fatalf("failed to parse tools/list response: %v\n%s", err, body)
	}
	if len(resp.Result.Tools) == 0 {
		t.Fatalf("no tools listed: %s", body)
	}

	writeTools := map[string]bool{"sim_import_bundles": true, "sim_start_version": true}
	for _, tool := range resp.Result.Tools {
		d := tool.Description
		if !strings.HasPrefix(d, "[Setup") && !strings.HasPrefix(d, "[Triage]") &&
			!strings.HasPrefix(d, "[Diagnose]") && !strings.HasPrefix(d, "[Drill-down") {
			t.Errorf("%s description must start with a layer tag ([Setup...], [Triage], [Diagnose], [Drill-down...]): %q", tool.Name, d)
		}
		if writeTools[tool.Name] != strings.HasPrefix(d, "[Setup, writes]") {
			t.Errorf("%s: only write tools may (and must) be tagged [Setup, writes]: %q", tool.Name, d)
		}
	}
}

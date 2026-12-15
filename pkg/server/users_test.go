package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	adminhandler "github.com/Yu-Jack/sim-gui/pkg/server/admin"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/chat"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	sharestore "github.com/Yu-Jack/sim-gui/pkg/server/sharing"
	"github.com/gorilla/websocket"
)

type identityTransport struct{}

func (identityTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	status, body := http.StatusOK, ""
	headers := make(http.Header)
	switch r.URL.Host {
	case "oauth.example.com":
		switch r.Header.Get("Cookie") {
		case "session=first":
			headers.Set("X-Auth-Request-Access-Token", "token-first")
		case "session=second":
			headers.Set("X-Auth-Request-Access-Token", "token-second")
		default:
			status = http.StatusUnauthorized
		}
	case "api.github.com":
		switch r.Header.Get("Authorization") {
		case "Bearer token-first":
			body = `{"id":101,"login":"example-user"}`
		case "Bearer token-second":
			body = `{"id":202,"login":"other-user"}`
		default:
			status = http.StatusUnauthorized
		}
	default:
		return nil, fmt.Errorf("unexpected host %s", r.URL.Host)
	}
	return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader(body))}, nil
}

type scopedTestRuntime struct {
	mu      sync.Mutex
	running map[string]bool
}

func (rt *scopedTestRuntime) Start(_ context.Context, name, _ string) error {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.running[name] = true
	return nil
}
func (rt *scopedTestRuntime) Running(_ context.Context, name string) (bool, error) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return rt.running[name], nil
}
func (rt *scopedTestRuntime) Stop(_ context.Context, name string) error {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	rt.running[name] = false
	return nil
}
func (rt *scopedTestRuntime) Clean(ctx context.Context, name string) error {
	return rt.Stop(ctx, name)
}
func (rt *scopedTestRuntime) Exec(context.Context, string, []string, []string) (string, string, error) {
	return "", "", nil
}
func (rt *scopedTestRuntime) ReadFile(context.Context, string, string) ([]byte, error) {
	return []byte("apiVersion: v1\nkind: Config\nclusters:\n- name: default\n  cluster:\n    server: https://localhost:6443\nusers:\n- name: default\n  user:\n    client-certificate-data: ZmFrZQ==\n    client-key-data: ZmFrZQ==\ncontexts:\n- name: default\n  context:\n    cluster: default\n    user: default\ncurrent-context: default\n"), nil
}
func (rt *scopedTestRuntime) Endpoint(_ context.Context, name string) (string, string, error) {
	return name + ".example.com", "6443", nil
}
func (rt *scopedTestRuntime) WaitReady(context.Context, string) error { return nil }

func testUsers(t *testing.T, root string, allowMCP bool) *userHandlers {
	t.Helper()
	identity, err := newIdentityResolver("oauth", "http://oauth.example.com/oauth2/auth", allowMCP)
	if err != nil {
		t.Fatal(err)
	}
	identity.client.Transport = identityTransport{}
	identity.record = func(user, login string) { adminhandler.RecordLogin(root, user, login) }
	base := &service.Service{Runtime: &scopedTestRuntime{running: make(map[string]bool)}}
	return &userHandlers{
		handlers: make(map[string]http.Handler), root: root, identity: identity, runtime: "docker",
		base: base, admin: adminhandler.NewHandler(root, base), shares: sharestore.NewStore(root),
	}
}

func requestUser(handler http.Handler, method, path, cookie string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, body)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("X-Auth-Request-User", "forged")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json, text/event-stream")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func testBundle(t *testing.T) ([]byte, string) {
	t.Helper()
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	file, err := writer.Create("bundle/example.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("example")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("file", "bundle.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(archive.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := form.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes(), form.FormDataContentType()
}

func TestScopedRESTAndMCP(t *testing.T) {
	root := t.TempDir()
	users := testUsers(t, root, false)
	if rec := requestUser(users, http.MethodGet, "/api/workspaces", "", nil, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("forged header accepted: %d", rec.Code)
	}
	if rec := requestUser(users, http.MethodPost, "/mcp", "", strings.NewReader("{}"), "application/json"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated MCP accepted: %d", rec.Code)
	}
	bundle, contentType := testBundle(t)
	var wg sync.WaitGroup
	for _, cookie := range []string{"session=first", "session=second"} {
		wg.Add(1)
		go func(cookie string) {
			defer wg.Done()
			rec := requestUser(users, http.MethodPost, "/api/workspaces", cookie, strings.NewReader(`{"name":"example"}`), "application/json")
			if rec.Code != http.StatusCreated {
				t.Errorf("create workspace: %d %s", rec.Code, rec.Body.String())
				return
			}
			rec = requestUser(users, http.MethodPost, "/api/workspaces/example/versions", cookie, bytes.NewReader(bundle), contentType)
			if rec.Code != http.StatusOK {
				t.Errorf("upload: %d %s", rec.Code, rec.Body.String())
				return
			}
			rec = requestUser(users, http.MethodPost, "/api/workspaces/example/versions/v1/start", cookie, nil, "")
			if rec.Code != http.StatusOK {
				t.Errorf("start: %d %s", rec.Code, rec.Body.String())
			}
		}(cookie)
	}
	wg.Wait()
	first := requestUser(users, http.MethodGet, "/api/workspaces/example/kubeconfig", "session=first", nil, "")
	second := requestUser(users, http.MethodGet, "/api/workspaces/example/kubeconfig", "session=second", nil, "")
	if first.Code != http.StatusOK || second.Code != http.StatusOK || first.Body.String() == second.Body.String() {
		t.Fatalf("exports not independently routed: %d %d", first.Code, second.Code)
	}
	if rec := requestUser(users, http.MethodPost, "/api/workspaces/example/versions/v1/stop", "session=first", nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("stop: %d", rec.Code)
	}
	if rec := requestUser(users, http.MethodGet, "/api/workspaces/example/versions/v1/status", "session=second", nil, ""); !strings.Contains(rec.Body.String(), `"running":true`) {
		t.Fatalf("second simulator affected: %s", rec.Body.String())
	}
	if rec := requestUser(users, http.MethodPut, "/api/workspaces/example", "session=first", strings.NewReader(`{"name":"first only"}`), "application/json"); rec.Code != http.StatusOK {
		t.Fatalf("rename: %d", rec.Code)
	}
	payload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"sim_list_workspaces","arguments":{}}}`
	rec := requestUser(users, http.MethodPost, "/mcp", "session=second", strings.NewReader(payload), "application/json")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "first only") || !strings.Contains(rec.Body.String(), "example") {
		t.Fatalf("MCP leaked another user's data: %d %s", rec.Code, rec.Body.String())
	}
	restarted := testUsers(t, root, false)
	if rec := requestUser(restarted, http.MethodGet, "/api/workspaces/example", "session=first", nil, ""); !strings.Contains(rec.Body.String(), "first only") {
		t.Fatalf("store was not reloaded: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(root, "users", "github-101", "data.json")); err != nil {
		t.Fatal(err)
	}
}

func TestAdminReadOnlyWorkspaceAccess(t *testing.T) {
	root := t.TempDir()
	users := testUsers(t, root, false)
	users.admins = map[string]bool{"github-101": true}
	targetDir := filepath.Join(root, "users", "github-202")
	if err := os.MkdirAll(targetDir, 0o700); err != nil {
		t.Fatal(err)
	}

	data := `{"example":{"name":"example","versions":[{"id":"v1","type":"support-bundle"}]}}`
	if err := os.WriteFile(filepath.Join(targetDir, "data.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	rec := requestUser(users, http.MethodGet, "/api/admin/users/github-202/workspaces/example", "session=first", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"example"`) {
		t.Fatalf("admin read-only workspace view: status %d, body %s", rec.Code, rec.Body.String())
	}

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/admin/users/github-202/workspaces/example/versions/v1/start"},
		{http.MethodDelete, "/api/admin/users/github-202/workspaces/example"},
		{http.MethodGet, "/api/admin/users/github-202/workspaces/example/versions/v1/kubeconfig"},
		{http.MethodGet, "/api/admin/users/github-202/workspaces/example/uploads"},
	} {
		rec := requestUser(users, tc.method, tc.path, "session=first", nil, "")
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: status %d, want %d", tc.method, tc.path, rec.Code, http.StatusForbidden)
		}
	}

	rec = requestUser(users, http.MethodGet, "/api/admin/users/github-202/workspaces/example", "session=second", nil, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-admin accessed another user's workspace: status %d", rec.Code)
	}

	runtime := users.base.Runtime.(*scopedTestRuntime)
	if len(runtime.running) != 0 {
		t.Fatalf("read-only access changed simulator state: %+v", runtime.running)
	}
}

func TestWorkspaceSharingIsReadOnlyAndRevocable(t *testing.T) {
	root := t.TempDir()
	users := testUsers(t, root, false)
	if rec := requestUser(users, http.MethodGet, "/api/workspaces", "session=second", nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("recipient sign-in: %d %s", rec.Code, rec.Body.String())
	}
	ownerDir := filepath.Join(root, "users", "github-101")
	if err := os.MkdirAll(ownerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	data := `{"example":{"name":"example","versions":[{"id":"v1","name":"support.zip","type":"support-bundle","path":"/private/extracted","bundlePath":"/private/archive.zip","kubeconfigPath":"/private/kubeconfig"}]}}`
	if err := os.WriteFile(filepath.Join(ownerDir, "data.json"), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	rec := requestUser(users, http.MethodPost, "/api/workspaces/example/shares", "session=first",
		strings.NewReader(`{"recipientLogin":"other-user"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create share: %d %s", rec.Code, rec.Body.String())
	}
	rec = requestUser(users, http.MethodGet, "/api/shared/workspaces", "session=second", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"workspace"`) || strings.Contains(rec.Body.String(), "/private/") {
		t.Fatalf("shared workspace list: %d %s", rec.Code, rec.Body.String())
	}
	rec = requestUser(users, http.MethodGet, "/api/shared/users/github-101/workspaces/example", "session=second", nil, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"example"`) || strings.Contains(rec.Body.String(), "/private/") {
		t.Fatalf("shared workspace view: %d %s", rec.Code, rec.Body.String())
	}
	rec = requestUser(users, http.MethodPut, "/api/shared/users/github-101/workspaces/example", "session=second",
		strings.NewReader(`{"name":"changed"}`), "application/json")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("shared workspace write status = %d, want forbidden", rec.Code)
	}
	rec = requestUser(users, http.MethodGet, "/api/shared/users/github-101/workspaces/example/versions/v1/kubeconfig", "session=second", nil, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("shared kubeconfig status = %d, want forbidden", rec.Code)
	}
	rec = requestUser(users, http.MethodGet, "/api/shared/users/github-101/workspaces/example/versions/v1/resource-yaml?type=secrets&name=example", "session=second", nil, "")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("shared Secret YAML status = %d, want forbidden", rec.Code)
	}
	rec = requestUser(users, http.MethodPost, "/api/shared/users/github-101/workspaces/example/resource-history", "session=second",
		strings.NewReader(`{"resource":"default/secrets/example"}`), "application/json")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("shared Secret history status = %d, want forbidden", rec.Code)
	}
	upgrader := websocket.Upgrader{}
	pi := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var init struct {
			Type  string `json:"type"`
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		}
		if err := conn.ReadJSON(&init); err != nil {
			return
		}
		if init.Type != "init" {
			t.Errorf("chat initialization message = %q", init.Type)
			return
		}
		hasWorkspaceTool := false
		for _, tool := range init.Tools {
			if tool.Name == "sim_list_workspaces" {
				hasWorkspaceTool = true
			}
			if tool.Name == "sim_get_kubeconfig" || tool.Name == "sim_import_bundles" || tool.Name == "sim_start_version" {
				t.Errorf("unsafe chat tool exposed: %s", tool.Name)
			}
		}
		if !hasWorkspaceTool {
			t.Error("workspace chat tools were not registered")
		}
		_ = conn.WriteJSON(map[string]string{"type": "ready"})
		_, _, _ = conn.ReadMessage()
	}))
	defer pi.Close()
	users.chat = chat.NewManager("ws" + strings.TrimPrefix(pi.URL, "http"))
	defer users.chat.Close()
	rec = requestUser(users, http.MethodPost, "/api/shared/users/github-101/workspaces/example/chat/sessions", "session=second",
		strings.NewReader(`{}`), "application/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("create shared AI session: %d %s", rec.Code, rec.Body.String())
	}
	var session struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil || session.ID == "" {
		t.Fatalf("shared AI session response: %s, %v", rec.Body.String(), err)
	}
	rec = requestUser(users, http.MethodDelete, "/api/workspaces/example/shares/github-202", "session=second", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("recipient revoked another user's share: %d %s", rec.Code, rec.Body.String())
	}
	rec = requestUser(users, http.MethodDelete, "/api/workspaces/example/shares/github-202", "session=first", nil, "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("owner revoke: %d %s", rec.Code, rec.Body.String())
	}
	rec = requestUser(users, http.MethodGet, "/api/shared/users/github-101/workspaces/example", "session=second", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("revoked workspace access status = %d", rec.Code)
	}
	rec = requestUser(users, http.MethodPost, "/api/shared/users/github-101/workspaces/example/chat/sessions/"+session.ID+"/messages", "session=second",
		strings.NewReader(`{"text":"inspect"}`), "application/json")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("revoked AI session remained accessible: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAdminWorkspaceReadOnlyRequestPolicy(t *testing.T) {
	tests := []struct {
		method string
		path   string
		allow  bool
	}{
		{http.MethodGet, "/workspaces/example", true},
		{http.MethodGet, "/workspaces/example/namespaces", true},
		{http.MethodGet, "/workspaces/example/diagnostics/overview/compare", true},
		{http.MethodPost, "/workspaces/example/diagnostics/overview/compare", false},
		{http.MethodGet, "/workspaces/example/versions/v1/diagnostics/logs/content", true},
		{http.MethodPost, "/workspaces/example/resource-history", true},
		{http.MethodPost, "/workspaces/example/vm-pods", true},
		{http.MethodPost, "/workspaces/example/versions/v1/start", false},
		{http.MethodGet, "/workspaces/example/versions/v1/kubeconfig", false},
		{http.MethodGet, "/workspaces/example/uploads", false},
		{http.MethodDelete, "/workspaces/example", false},
		{http.MethodGet, "/capabilities", false},
	}
	for _, tc := range tests {
		if got := adminWorkspaceReadOnlyRequest(tc.method, tc.path); got != tc.allow {
			t.Errorf("%s %s: allowed %t, want %t", tc.method, tc.path, got, tc.allow)
		}
	}
}

func TestOptionalMCPBypassUsesOnlyLocalScope(t *testing.T) {
	users := testUsers(t, t.TempDir(), true)
	rec := requestUser(users, http.MethodPost, "/api/workspaces", "session=first", strings.NewReader(`{"name":"private"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Body.String())
	}
	payload := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"sim_list_workspaces","arguments":{}}}`
	rec = requestUser(users, http.MethodPost, "/mcp", "", strings.NewReader(payload), "application/json")
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "private") {
		t.Fatalf("bypass did not use local scope: %d %s", rec.Code, rec.Body.String())
	}
}

func TestLocalIdentityIgnoresHeaders(t *testing.T) {
	resolver, err := newIdentityResolver("local", "", false)
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/workspaces", nil)
	req.Header.Set("X-Auth-Request-User", "../../other")
	if got, err := resolver.user(req); err != nil || got != "local" {
		t.Fatalf("local identity = %q, %v", got, err)
	}

}

func TestOAuthRejectsInvalidSessionAndNeverUsesClientIdentity(t *testing.T) {
	users := testUsers(t, t.TempDir(), false)
	for _, cookie := range []string{"", "session=invalid"} {
		rec := requestUser(users, http.MethodGet, "/api/workspaces", cookie, nil, "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("cookie %q: expected unauthorized, got %d", cookie, rec.Code)
		}
	}
	rec := requestUser(users, http.MethodPost, "/api/workspaces", "session=first", strings.NewReader(`{"name":"only-first"}`), "application/json")
	if rec.Code != http.StatusCreated {
		t.Fatal(rec.Body.String())
	}
	rec = requestUser(users, http.MethodGet, "/api/workspaces/only-first", "session=second", nil, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("another user's workspace accessible: %d %s", rec.Code, rec.Body.String())
	}
}

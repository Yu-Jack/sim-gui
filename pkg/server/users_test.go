package server

import (
	"archive/zip"
	"bytes"
	"context"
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
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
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
	base := &service.Service{Runtime: &scopedTestRuntime{running: make(map[string]bool)}}
	return &userHandlers{
		handlers: make(map[string]http.Handler), root: root, identity: identity, runtime: "docker",
		base: base, admin: adminhandler.NewHandler(root, base),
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

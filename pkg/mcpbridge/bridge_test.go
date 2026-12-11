package mcpbridge

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/api/version"
	"github.com/Yu-Jack/sim-gui/pkg/server/api/workspace"
	servermcp "github.com/Yu-Jack/sim-gui/pkg/server/mcp"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
)

func testBundle(t *testing.T, path, text string) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	part, err := writer.Create("metadata.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if path != "" {
		if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return data.Bytes()
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testLargeBundle(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "large.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(f)
	entry, err := writer.CreateHeader(&zip.FileHeader{Name: "example/data", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.CopyN(entry, zeroReader{}, service.UploadChunkSize+1); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestUploadResumesAfterCancellation(t *testing.T) {
	server, _ := testServer(t)
	base, _ := url.Parse(server.URL)
	path := testLargeBundle(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var mu sync.Mutex
	counts := make(map[string]int)
	client := server.Client()
	transport := client.Transport
	client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp, err := transport.RoundTrip(r)
		if r.Method == http.MethodPut {
			mu.Lock()
			counts[r.URL.Path]++
			mu.Unlock()
			if strings.HasSuffix(r.URL.Path, "/chunks/0") && err == nil {
				cancel()
			}
		}
		return resp, err
	})
	noStart := false
	request := service.ImportBundlesRequest{Paths: []string{path}, Workspace: "example", AutoStart: &noStart}
	if _, err := upload(ctx, client, base, request); err == nil {
		t.Fatal("canceled upload succeeded")
	}
	var sessions []*service.UploadSession
	if err := uploadGet(context.Background(), server.Client(), base.String()+"/api/workspaces/example/uploads?mode=mcp", &sessions); err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 1 || len(sessions[0].Chunks) != 1 {
		t.Fatalf("cancellation did not retain confirmed chunk: %+v", sessions)
	}
	client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodPut {
			mu.Lock()
			counts[r.URL.Path]++
			mu.Unlock()
		}
		return transport.RoundTrip(r)
	})
	result, err := upload(context.Background(), client, base, request)
	if err != nil || len(result.Versions) != 1 {
		t.Fatalf("resume: %+v, %v", result, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(counts) != 2 {
		t.Fatalf("unexpected chunk requests: %+v", counts)
	}
	for path, count := range counts {
		if count != 1 {
			t.Fatalf("chunk %s sent %d times", path, count)
		}
	}
}

func TestUploadReconcilesLostResponseAndRetriesRateLimit(t *testing.T) {
	server, _ := testServer(t)
	base, _ := url.Parse(server.URL)
	path := testLargeBundle(t)
	client := server.Client()
	transport := client.Transport
	var mu sync.Mutex
	counts := make(map[string]int)
	client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodPut {
			return transport.RoundTrip(r)
		}
		mu.Lock()
		counts[r.URL.Path]++
		count := counts[r.URL.Path]
		mu.Unlock()
		if strings.HasSuffix(r.URL.Path, "/chunks/1") && count == 1 {
			return &http.Response{StatusCode: 429, Status: "429 Too Many Requests", Header: make(http.Header), Body: io.NopCloser(strings.NewReader("rate limited")), Request: r}, nil
		}
		resp, err := transport.RoundTrip(r)
		if strings.HasSuffix(r.URL.Path, "/chunks/0") && count == 1 && err == nil {
			resp.Body.Close()
			return nil, context.DeadlineExceeded
		}
		return resp, err
	})
	noStart := false
	result, err := upload(context.Background(), client, base, service.ImportBundlesRequest{
		Paths: []string{path}, Workspace: "example", AutoStart: &noStart,
	})
	if err != nil || len(result.Versions) != 1 {
		t.Fatalf("upload after transient errors: %+v, %v", result, err)
	}
	mu.Lock()
	defer mu.Unlock()
	for path, count := range counts {
		want := 1
		if strings.HasSuffix(path, "/chunks/1") {
			want = 2
		}
		if count != want {
			t.Fatalf("chunk %s sent %d times, want %d", path, count, want)
		}
	}
}

func TestUploadReconcilesLostCreateAndCompleteResponses(t *testing.T) {
	server, svc := testServer(t)
	base, _ := url.Parse(server.URL)
	path := filepath.Join(t.TempDir(), "bundle.zip")
	testBundle(t, path, "bundleName: example\n")
	client := server.Client()
	transport := client.Transport
	var createCalls, completeCalls int
	client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		resp, err := transport.RoundTrip(r)
		if err != nil || r.Method != http.MethodPost {
			return resp, err
		}
		if r.URL.Path == "/api/workspaces/example/uploads" {
			createCalls++
		} else if strings.HasSuffix(r.URL.Path, "/complete") {
			completeCalls++
		} else {
			return resp, nil
		}
		resp.Body.Close()
		return nil, context.DeadlineExceeded
	})
	noStart := false
	result, err := upload(context.Background(), client, base, service.ImportBundlesRequest{
		Paths: []string{path}, Workspace: "example", AutoStart: &noStart,
	})
	if err != nil || len(result.Versions) != 1 || createCalls != 1 || completeCalls != 1 {
		t.Fatalf("reconcile: result=%+v err=%v create=%d complete=%d", result, err, createCalls, completeCalls)
	}
	ws, err := svc.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 {
		t.Fatalf("unexpected versions: %+v, %v", ws, err)
	}
}

func TestUploadRequiresExistingWorkspaceBeforeReadingFiles(t *testing.T) {
	server, _ := testServer(t)
	base, _ := url.Parse(server.URL)
	for _, workspace := range []string{"", "missing"} {
		_, err := upload(context.Background(), server.Client(), base, service.ImportBundlesRequest{
			Workspace: workspace, Paths: []string{"/nonexistent/example.zip"},
		})
		if err == nil || (!strings.Contains(err.Error(), "workspace") && !strings.Contains(err.Error(), "404")) {
			t.Fatalf("workspace %q: %v", workspace, err)
		}
	}
}

func TestUploadAuthenticationFailureIsExplicit(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "session expired", http.StatusUnauthorized)
	}))
	defer server.Close()
	base, _ := url.Parse(server.URL)
	_, err := upload(context.Background(), server.Client(), base, service.ImportBundlesRequest{
		Workspace: "example", Paths: []string{"/nonexistent/example.zip"},
	})
	if err == nil || !strings.Contains(err.Error(), "401") || calls != 1 {
		t.Fatalf("authentication failure: calls=%d, err=%v", calls, err)
	}
}

func TestMatchingUploadIncludesContentAndOptions(t *testing.T) {
	files := []service.UploadFile{{Name: "bundle.zip", Size: 1, SHA256: strings.Repeat("a", 64), Mtime: "2026-01-10T08:00:00Z"}}
	options := service.UploadImportOptions{AutoStart: true}
	session := &service.UploadSession{Workspace: "example", Mode: "mcp", State: "uploading", Files: files, Import: &options}
	if !matchingUpload(session, "example", files, options) {
		t.Fatal("identical upload did not match")
	}
	other := append([]service.UploadFile(nil), files...)
	other[0].SHA256 = strings.Repeat("b", 64)
	if matchingUpload(session, "example", other, options) || matchingUpload(session, "example", files, service.UploadImportOptions{WaitReady: true}) {
		t.Fatal("different content or options matched")
	}
}

func TestUploadDifferentContentAndOptionsCreateSessions(t *testing.T) {
	server, _ := testServer(t)
	base, _ := url.Parse(server.URL)
	path := filepath.Join(t.TempDir(), "bundle.zip")
	testBundle(t, path, "bundleName: first\n")
	noStart, start := false, true
	for i, option := range []*bool{&noStart, &start, &noStart} {
		if i == 2 {
			testBundle(t, path, "bundleName: different\n")
		}
		ctx, cancel := context.WithCancel(context.Background())
		client := server.Client()
		transport := client.Transport
		client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if r.Method == http.MethodPut {
				cancel()
				return nil, context.Canceled
			}
			return transport.RoundTrip(r)
		})
		_, err := upload(ctx, client, base, service.ImportBundlesRequest{
			Paths: []string{path}, Workspace: "example", AutoStart: option,
		})
		cancel()
		if err == nil {
			t.Fatal("canceled upload succeeded")
		}
	}
	var sessions []*service.UploadSession
	if err := uploadGet(context.Background(), server.Client(), base.String()+"/api/workspaces/example/uploads?mode=mcp", &sessions); err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 3 {
		t.Fatalf("different imports shared a session: %+v", sessions)
	}
}

func TestUploadAllowsEmptySplitPart(t *testing.T) {
	server, _ := testServer(t)
	base, _ := url.Parse(server.URL)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bundle.zip.001"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	testBundle(t, filepath.Join(dir, "bundle.zip.002"), "bundleName: example\n")
	noStart := false
	result, err := upload(context.Background(), server.Client(), base, service.ImportBundlesRequest{
		Paths: []string{dir}, Workspace: "example", AutoStart: &noStart,
	})
	if err != nil || len(result.Versions) != 1 || len(result.Versions[0].SourceFiles) != 2 {
		t.Fatalf("import empty split part: %+v, %v", result, err)
	}
}

func testServer(t *testing.T) (*httptest.Server, *service.Service) {
	t.Helper()
	handler, svc := testHandler(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server, svc
}

func testHandler(t *testing.T) (http.Handler, *service.Service) {
	t.Helper()
	dir := t.TempDir()
	store, err := jsonstore.NewJSONStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateWorkspace(model.Workspace{Name: "example"}); err != nil {
		t.Fatal(err)
	}
	svc := &service.Service{Store: store, DataDir: dir}
	mux := http.NewServeMux()
	mux.Handle("/mcp", servermcp.NewHandler(svc))
	workspace.NewHandler(svc).RegisterRoutes(mux)
	version.NewHandler(svc).RegisterRoutes(mux)
	return mux, svc
}

func TestBridgeImportsLocalFilesAndForwardsTools(t *testing.T) {
	server, svc := testServer(t)
	ctx := context.Background()
	proxy, remote, err := connect(ctx, server.URL, false)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	a, b := sdkmcp.NewInMemoryTransports()
	serverSession, err := proxy.Connect(ctx, a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(ctx, b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	dir := t.TempDir()
	testBundle(t, filepath.Join(dir, "bundle_2026-01-10T12-00-00Z.zip"), "bundleName: later\n")
	split := testBundle(t, "", "bundleName: earlier\n")
	base := filepath.Join(dir, "bundle_2026-01-10T08-00-00Z.zip")
	if err := os.WriteFile(base+".001", split[:len(split)/2], 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(base+".002", split[len(split)/2:], 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "sim_import_bundles",
		Arguments: map[string]any{"paths": []string{dir}, "workspace": "example", "autoStart": false},
	})
	if err != nil || result.IsError {
		t.Fatalf("import: result=%+v err=%v", result, err)
	}
	text := result.Content[0].(*sdkmcp.TextContent).Text
	if !strings.Contains(text, "2026-01-10T08:00:00Z") || !strings.Contains(text, "| 2 |") {
		t.Fatalf("missing sorted split bundle in result: %s", text)
	}
	ws, err := svc.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 2 || !strings.Contains(ws.Versions[0].SupportBundleName, "08-00-00") {
		t.Fatalf("unexpected workspace: %+v, %v", ws, err)
	}
	result, err = session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name:      "sim_import_bundles",
		Arguments: map[string]any{"paths": []string{filepath.Join(dir, "bundle_2026-01-10T12-00-00Z.zip")}, "workspace": "example", "autoStart": false},
	})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*sdkmcp.TextContent).Text, "`v3`") {
		t.Fatalf("append import: %+v, %v", result, err)
	}
	result, err = session.CallTool(ctx, &sdkmcp.CallToolParams{Name: "sim_list_workspaces", Arguments: map[string]any{}})
	if err != nil || result.IsError || !strings.Contains(result.Content[0].(*sdkmcp.TextContent).Text, "example") {
		t.Fatalf("forwarded call: %+v, %v", result, err)
	}
	entries, err := filepath.Glob(filepath.Join(svc.DataDir, ".import-upload-*"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary files remain: %v, %v", entries, err)
	}

	result, err = session.CallTool(ctx, &sdkmcp.CallToolParams{
		Name: "sim_import_bundles", Arguments: map[string]any{"paths": []string{filepath.Join(dir, "missing.zip")}},
	})
	if err != nil || !result.IsError {
		t.Fatalf("missing file must be a tool error: %+v, %v", result, err)
	}
}

func TestBridgeForwardsHeaderFileHeadersToMCPAndUpload(t *testing.T) {
	handler, svc := testHandler(t)
	var mu sync.Mutex
	seen := make(map[string]bool)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "session=example-token" ||
			r.Header.Get("X-Example-Client") != "bridge-test" {
			http.Error(w, "missing expected headers", http.StatusUnauthorized)
			return
		}
		mu.Lock()
		seen[r.URL.Path] = true
		mu.Unlock()
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()

	headerFile := filepath.Join(t.TempDir(), "headers.txt")
	if err := os.WriteFile(headerFile, []byte("# bridge authentication\nCookie: session=example-token\nX-Example-Client: bridge-test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	headers, err := readHeaderFile(headerFile)
	if err != nil {
		t.Fatal(err)
	}
	proxy, remote, err := connectWithHeaders(context.Background(), server.URL, false, headers)
	if err != nil {
		t.Fatal(err)
	}
	defer remote.Close()
	a, b := sdkmcp.NewInMemoryTransports()
	serverSession, err := proxy.Connect(context.Background(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), b, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()

	path := filepath.Join(t.TempDir(), "bundle.zip")
	testBundle(t, path, "bundleName: example\n")
	result, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name:      "sim_import_bundles",
		Arguments: map[string]any{"paths": []string{path}, "workspace": "example", "autoStart": false},
	})
	if err != nil || result.IsError {
		t.Fatalf("import with headers: result=%+v err=%v", result, err)
	}
	if ws, err := svc.Store.GetWorkspace("example"); err != nil || len(ws.Versions) != 1 {
		t.Fatalf("upload did not import the bundle: %+v, %v", ws, err)
	}

	mu.Lock()
	defer mu.Unlock()
	if !seen["/mcp"] || !seen["/api/workspaces/example/uploads"] {
		t.Fatalf("headers were not sent to MCP and upload endpoints: %+v", seen)
	}
}

func TestReadHeaderFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "headers.txt")
	if err := os.WriteFile(path, []byte("# credentials\n\nCookie: session=example-token\r\nX-Example-Value: value:with-colon\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	headers, err := readHeaderFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := headers.Get("Cookie"); got != "session=example-token" {
		t.Fatalf("Cookie header = %q", got)
	}
	if got := headers.Get("X-Example-Value"); got != "value:with-colon" {
		t.Fatalf("custom header = %q", got)
	}
}

func TestReadHeaderFileRejectsInvalidInput(t *testing.T) {
	for name, content := range map[string]string{
		"missing-colon": "invalid header\n",
		"invalid-name":  "Bad Header: value\n",
		"invalid-value": "X-Example: valid\rInjected: value\n",
		"empty":         "# no headers\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "headers.txt")
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := readHeaderFile(path); err == nil {
				t.Fatal("expected invalid header file to be rejected")
			}
		})
	}
}

func TestRunRejectsHeaderFileOverHTTP(t *testing.T) {
	headerFile := filepath.Join(t.TempDir(), "headers.txt")
	if err := os.WriteFile(headerFile, []byte("Cookie: session=example-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := RunWithHeaders(context.Background(), "http://example.invalid", false, headerFile)
	if err == nil || !strings.Contains(err.Error(), "requires HTTPS") {
		t.Fatalf("expected HTTPS requirement error, got %v", err)
	}
}

func TestBridgeWithHeadersAndInsecureTLS(t *testing.T) {
	handler, _ := testHandler(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "session=example-token" {
			http.Error(w, "missing expected cookie", http.StatusUnauthorized)
			return
		}
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()

	headers := http.Header{"Cookie": []string{"session=example-token"}}
	if err := validateHeaderTransport(server.URL, headers); err != nil {
		t.Fatal(err)
	}
	_, session, err := connectWithHeaders(context.Background(), server.URL, true, headers)
	if err != nil {
		t.Fatalf("connect with headers and insecure TLS: %v", err)
	}
	defer session.Close()
	if _, err := session.ListTools(context.Background(), nil); err != nil {
		t.Fatalf("list tools with headers: %v", err)
	}
}

func TestUploadFailureCleansTemporaryFiles(t *testing.T) {
	server, svc := testServer(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.zip")
	if err := os.WriteFile(path, []byte("not a zip"), 0o600); err != nil {
		t.Fatal(err)
	}

	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	noStart := false
	_, err = upload(context.Background(), server.Client(), base, service.ImportBundlesRequest{
		Paths: []string{path}, Workspace: "example", AutoStart: &noStart,
	})
	if err == nil || !strings.Contains(err.Error(), "failed to import") {
		t.Fatalf("expected import error, got %v", err)
	}
	entries, err := filepath.Glob(filepath.Join(svc.DataDir, ".import-upload-*"))
	if err != nil || len(entries) != 0 {
		t.Fatalf("temporary files remain: %v, %v", entries, err)
	}
	ws, err := svc.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 0 {
		data, _ := json.Marshal(ws)
		t.Fatalf("unexpected partial version: %s, %v", data, err)
	}
}

func TestUploadPreservesDirectoryGroupingAndTimestamps(t *testing.T) {
	server, svc := testServer(t)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	var dirs []string
	for i, stamp := range []string{"2026-01-10T12:00:00Z", "2026-01-10T08:00:00Z"} {
		dir := filepath.Join(root, string(rune('a'+i)))
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, "bundle.zip")
		testBundle(t, path, "bundleName: example\n")
		mtime, err := time.Parse(time.RFC3339, stamp)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
		dirs = append(dirs, dir)
	}
	noStart := false
	result, err := upload(context.Background(), server.Client(), base, service.ImportBundlesRequest{
		Paths: dirs, Workspace: "example", AutoStart: &noStart,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Versions) != 2 || result.Versions[0].Timestamp != "2026-01-10T08:00:00Z" ||
		result.Versions[1].Timestamp != "2026-01-10T12:00:00Z" {
		t.Fatalf("unexpected versions: %+v", result.Versions)
	}
	if result.Versions[0].SourceFiles[0] != "bundle.zip" {
		t.Fatalf("server staging path exposed: %+v", result.Versions[0].SourceFiles)
	}
	ws, err := svc.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 2 {
		t.Fatalf("unexpected workspace: %+v, %v", ws, err)
	}
}

type fakeRuntime struct {
	started string
	err     error
}

func (r *fakeRuntime) Start(_ context.Context, name, _ string) error {
	r.started = name
	return r.err
}
func (*fakeRuntime) Running(context.Context, string) (bool, error) { return true, nil }
func (*fakeRuntime) Stop(context.Context, string) error            { return nil }
func (*fakeRuntime) Clean(context.Context, string) error           { return nil }
func (*fakeRuntime) Exec(context.Context, string, []string, []string) (string, string, error) {
	return "", "", nil
}
func (*fakeRuntime) ReadFile(context.Context, string, string) ([]byte, error) { return nil, nil }
func (*fakeRuntime) Endpoint(context.Context, string) (string, string, error) {
	return "", "", nil
}
func (*fakeRuntime) WaitReady(context.Context, string) error { return nil }

func TestUploadStartsSimulatorWhenRequested(t *testing.T) {
	server, svc := testServer(t)
	runtime := &fakeRuntime{}
	svc.Runtime = runtime
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "bundle.zip")
	testBundle(t, path, "bundleName: example\n")
	result, err := upload(context.Background(), server.Client(), base, service.ImportBundlesRequest{
		Paths: []string{path}, Workspace: "example", WaitReady: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if runtime.started != svc.InstanceName("example", "v1") || len(result.Versions) != 1 || !result.Versions[0].Ready {
		t.Fatalf("simulator did not start and become ready: %q, %+v", runtime.started, result.Versions)
	}
	runtime.err = errors.New("simulator start failed")
	result, err = upload(context.Background(), server.Client(), base, service.ImportBundlesRequest{
		Paths: []string{path}, Workspace: "example",
	})
	if err != nil || len(result.Versions) != 1 || result.Versions[0].StartError != "simulator start failed" {
		t.Fatalf("start error not surfaced: %+v, %v", result, err)
	}
}

func TestBridgeTLSVerification(t *testing.T) {
	server, _ := testServer(t)
	tlsServer := httptest.NewTLSServer(server.Config.Handler)
	defer tlsServer.Close()
	if _, session, err := connect(context.Background(), tlsServer.URL, false); err == nil {
		session.Close()
		t.Fatal("expected untrusted certificate to be rejected")
	}
	_, session, err := connect(context.Background(), tlsServer.URL, true)
	if err != nil {
		t.Fatalf("explicit insecure connection failed: %v", err)
	}
	session.Close()
}

func TestBridgeStdioHelper(t *testing.T) {
	serverURL := os.Getenv("SIM_GUI_BRIDGE_TEST_URL")
	if serverURL == "" {
		return
	}
	if err := Run(context.Background(), serverURL, false); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestBridgeStdioImport(t *testing.T) {
	server, svc := testServer(t)
	command := exec.Command(os.Args[0], "-test.run=^TestBridgeStdioHelper$")
	command.Env = append(os.Environ(), "SIM_GUI_BRIDGE_TEST_URL="+server.URL)
	command.Stderr = os.Stderr
	client := sdkmcp.NewClient(&sdkmcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &sdkmcp.CommandTransport{Command: command}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	path := filepath.Join(t.TempDir(), "bundle.zip")
	testBundle(t, path, "bundleName: example\n")
	result, err := session.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name:      "sim_import_bundles",
		Arguments: map[string]any{"paths": []string{path}, "workspace": "example", "autoStart": false},
	})
	if err != nil || result.IsError {
		t.Fatalf("stdio import: %+v, %v", result, err)
	}
	ws, err := svc.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 {
		t.Fatalf("unexpected workspace: %+v, %v", ws, err)
	}
}

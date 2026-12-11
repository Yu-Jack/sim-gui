package version

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	jsonstore "github.com/Yu-Jack/sim-gui/pkg/server/store/json"
)

func testDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func testUploadHandler(t *testing.T) (*Handler, *http.ServeMux) {
	t.Helper()
	dir := t.TempDir()
	store, err := jsonstore.NewJSONStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateWorkspace(model.Workspace{Name: "example"}); err != nil {
		t.Fatal(err)
	}
	h := NewHandler(&service.Service{Store: store, DataDir: dir, UserKey: "user-1"})
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return h, mux
}

func testRestartHandler(t *testing.T, h *Handler) *Handler {
	t.Helper()
	store, err := jsonstore.NewJSONStore(filepath.Join(h.DataDir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(&service.Service{Store: store, DataDir: h.DataDir, UserKey: h.UserKey})
}

func testRequest(mux *http.ServeMux, method, path string, body []byte, digest string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewReader(body))
	if digest != "" {
		req.Header.Set("X-Chunk-SHA256", digest)
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func testCreateUpload(t *testing.T, mux *http.ServeMux, files []resumableFile) uploadSession {
	t.Helper()
	data, err := json.Marshal(struct {
		Files []resumableFile `json:"files"`
	}{files})
	if err != nil {
		t.Fatal(err)
	}
	rec := testRequest(mux, "POST", "/api/workspaces/example/uploads", data, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var session uploadSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func testZip(t *testing.T) []byte {
	t.Helper()
	var data bytes.Buffer
	writer := zip.NewWriter(&data)
	f, err := writer.Create("example/data.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("fictional bundle")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestResumableBatchChecksumFailureAndRestart(t *testing.T) {
	h, mux := testUploadHandler(t)
	data := testZip(t)
	body, err := json.Marshal(struct {
		Files  []resumableFile              `json:"files"`
		Mode   string                       `json:"mode"`
		Import *service.UploadImportOptions `json:"import"`
	}{
		Files: []resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: strings.Repeat("0", 64), Mtime: "2026-01-10T08:00:00Z"}},
		Mode:  "mcp", Import: &service.UploadImportOptions{},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec := testRequest(mux, "POST", "/api/workspaces/example/uploads", body, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var session uploadSession
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	sessionPath := "/api/workspaces/example/uploads/" + session.ID
	browser := testCreateUpload(t, mux, []resumableFile{{Name: "browser.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	rec = testRequest(mux, "GET", "/api/workspaces/example/uploads", nil, "")
	if !strings.Contains(rec.Body.String(), browser.ID) || strings.Contains(rec.Body.String(), session.ID) {
		t.Fatalf("browser session list contains wrong modes: %s", rec.Body)
	}
	rec = testRequest(mux, "GET", "/api/workspaces/example/uploads?mode=mcp", nil, "")
	if !strings.Contains(rec.Body.String(), session.ID) || strings.Contains(rec.Body.String(), browser.ID) {
		t.Fatalf("batch session list contains wrong modes: %s", rec.Body)
	}
	rec = testRequest(mux, "PUT", sessionPath+"/files/0/chunks/0", data, testDigest(data))
	if rec.Code != http.StatusOK {
		t.Fatalf("chunk: %d %s", rec.Code, rec.Body)
	}
	rec = testRequest(mux, "POST", sessionPath+"/complete", nil, "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		rec = testRequest(mux, "GET", sessionPath, nil, "")
		if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
		if session.State != "processing" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("batch did not finish")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if session.State != "failed" || !strings.Contains(session.Error, "checksum mismatch") {
		t.Fatalf("expected checksum failure: %+v", session)
	}
	rec = testRequest(mux, "POST", sessionPath+"/complete", nil, "")
	if rec.Code != http.StatusConflict {
		t.Fatalf("failed batch must not restart: %d %s", rec.Code, rec.Body)
	}

	session.State = "processing"
	session.Error = ""
	if err := h.uploadStorage.Save(&session); err != nil {
		t.Fatal(err)
	}
	restarted := testRestartHandler(t, h)
	restartMux := http.NewServeMux()
	restarted.RegisterRoutes(restartMux)
	rec = testRequest(restartMux, "GET", sessionPath, nil, "")
	if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.State != "failed" || !strings.Contains(session.Error, "Server restarted") {
		t.Fatalf("interrupted batch must fail safely: %+v", session)
	}
}

func TestResumableChunkValidationAndRecovery(t *testing.T) {
	h, mux := testUploadHandler(t)
	data := []byte("example data")
	session := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	path := fmt.Sprintf("/api/workspaces/example/uploads/%s/files/0/chunks/0", session.ID)
	for _, tc := range []struct {
		name string
		body []byte
		hash string
		want int
	}{
		{"wrong size", data[:3], testDigest(data), 400},
		{"wrong checksum", data, strings.Repeat("0", 64), 400},
		{"save", data, testDigest(data), 200},
		{"repeat", data, testDigest(data), 200},
		{"conflict", []byte("other  data!"), testDigest([]byte("other  data!")), 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := testRequest(mux, "PUT", path, tc.body, tc.hash)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
		})
	}
	restarted := testRestartHandler(t, h)
	saved, err := restarted.uploadStorage.Load(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if saved.SavedBytes != int64(len(data)) || saved.Chunks["0-0"] != testDigest(data) {
		t.Fatalf("incorrect recovered progress: %+v", saved)
	}
	saved.Chunks = map[string]string{}
	saved.SavedBytes = 0
	if err := h.uploadStorage.Save(saved); err != nil {
		t.Fatal(err)
	}
	restarted = testRestartHandler(t, h)
	saved, err = restarted.uploadStorage.Load(session.ID)
	if err != nil || saved.SavedBytes != int64(len(data)) {
		t.Fatalf("recover renamed chunk: %+v %v", saved, err)
	}
	chunkPath := filepath.Join(h.uploadStorage.Dir(session.ID), "chunk-0-0-"+testDigest(data))
	if err := os.WriteFile(chunkPath, bytes.Repeat([]byte("x"), len(data)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := testRestartHandler(t, h).uploadStorage.Load(session.ID); err == nil {
		t.Fatal("corrupt chunk accepted after restart")
	}
	other := NewHandler(&service.Service{Store: h.Store, DataDir: h.DataDir, UserKey: "user-2"})
	if _, err := other.uploadStorage.Load(session.ID); err == nil {
		t.Fatal("different owner read session")
	}
	restarted = testRestartHandler(t, h)
	restartMux := http.NewServeMux()
	restarted.RegisterRoutes(restartMux)
	rec := testRequest(restartMux, "GET", "/api/workspaces/example/uploads", nil, "")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "damaged") {
		t.Fatalf("corrupted session not reported: %d %s", rec.Code, rec.Body)
	}
	rec = testRequest(restartMux, "DELETE", "/api/workspaces/example/uploads/"+session.ID, nil, "")
	if rec.Code != 204 {
		t.Fatalf("delete corrupted session: %d %s", rec.Code, rec.Body)
	}
	rec = testRequest(mux, "GET", "/api/workspaces/missing/uploads/"+session.ID, nil, "")
	if rec.Code != 404 {
		t.Fatalf("missing workspace status = %d", rec.Code)
	}
}

func TestResumableConcurrentConflict(t *testing.T) {
	h, mux := testUploadHandler(t)
	a, b := []byte("aaaa"), []byte("bbbb")
	session := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: 4, SHA256: testDigest(a)}})
	path := fmt.Sprintf("/api/workspaces/example/uploads/%s/files/0/chunks/0", session.ID)
	results := make(chan int, 2)
	var wg sync.WaitGroup
	for _, data := range [][]byte{a, b} {
		wg.Add(1)
		go func(data []byte) {
			defer wg.Done()
			results <- testRequest(mux, "PUT", path, data, testDigest(data)).Code
		}(data)
	}
	wg.Wait()
	close(results)
	success := 0
	for code := range results {
		if code == 200 {
			success++
		} else if code != 409 && code != 429 {
			t.Fatalf("unexpected status %d", code)
		}
	}
	if success != 1 {
		t.Fatalf("successful writes = %d", success)
	}
	saved, err := h.uploadStorage.Load(session.ID)
	if err != nil || saved.SavedBytes != 4 {
		t.Fatalf("saved = %+v, %v", saved, err)
	}
}

func TestResumableMultipleTransportChunks(t *testing.T) {
	h, mux := testUploadHandler(t)
	data := append(bytes.Repeat([]byte("x"), service.UploadChunkSize), []byte("end")...)
	session := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	base := fmt.Sprintf("/api/workspaces/example/uploads/%s/files/0/chunks/", session.ID)
	for _, tc := range []struct {
		index string
		body  []byte
		want  int
	}{
		{"1", data[service.UploadChunkSize:], 200},
		{"0", data[:100], 400},
		{"0", data[:service.UploadChunkSize], 200},
		{"2", []byte("x"), 400},
	} {
		rec := testRequest(mux, "PUT", base+tc.index, tc.body, testDigest(tc.body))
		if rec.Code != tc.want {
			t.Fatalf("chunk %s: %d %s", tc.index, rec.Code, rec.Body)
		}
	}
	saved, err := testRestartHandler(t, h).uploadStorage.Load(session.ID)
	if err != nil || saved.SavedBytes != int64(len(data)) || len(saved.Chunks) != 2 {
		t.Fatalf("recovered = %+v, %v", saved, err)
	}
}

func TestResumableActivityExtendsExpiry(t *testing.T) {
	h, mux := testUploadHandler(t)
	data := []byte("example")
	session := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	path := fmt.Sprintf("/api/workspaces/example/uploads/%s/files/0/chunks/0", session.ID)
	for i := 0; i < 2; i++ {
		session.ExpiresAt = time.Now().Add(time.Hour)
		if err := h.uploadStorage.Save(&session); err != nil {
			t.Fatal(err)
		}
		rec := testRequest(mux, "PUT", path, data, testDigest(data))
		if rec.Code != 200 {
			t.Fatalf("put: %d %s", rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
		if time.Until(session.ExpiresAt) < 23*time.Hour {
			t.Fatalf("expiry not renewed: %s", session.ExpiresAt)
		}
	}
}

func TestResumableProcessingRecovery(t *testing.T) {
	h, mux := testUploadHandler(t)
	data := testZip(t)
	session := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	path := fmt.Sprintf("/api/workspaces/example/uploads/%s", session.ID)
	if rec := testRequest(mux, "PUT", path+"/files/0/chunks/0", data, testDigest(data)); rec.Code != 200 {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	saved, err := h.uploadStorage.Load(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	saved.State = "processing"
	if err := h.uploadStorage.Save(saved); err != nil {
		t.Fatal(err)
	}
	restarted := testRestartHandler(t, h)
	if err := restarted.CleanupUploads(); err != nil {
		t.Fatal(err)
	}
	newMux := http.NewServeMux()
	restarted.RegisterRoutes(newMux)
	deadline := time.Now().Add(10 * time.Second)
	for {
		rec := testRequest(newMux, "GET", path, nil, "")
		if rec.Code != 200 {
			t.Fatalf("get: %d %s", rec.Code, rec.Body)
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &session); err != nil {
			t.Fatal(err)
		}
		if session.State == "failed" {
			t.Fatalf("import failed: %s", session.Error)
		}
		if session.State == "complete" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("recovered import did not complete")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if session.VersionID == "" || session.SavedBytes != int64(len(data)) {
		t.Fatalf("completed session = %+v", session)
	}
	if _, err := os.Stat(filepath.Join(h.uploadStorage.Dir(session.ID), "chunk-0-0-"+testDigest(data))); !os.IsNotExist(err) {
		t.Fatalf("chunk remains after completion: %v", err)
	}
	ws, err := restarted.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 {
		t.Fatalf("versions = %+v, %v", ws, err)
	}
}

func TestResumableImportsAndIdempotentRecovery(t *testing.T) {
	for _, kind := range []string{"single", "split", "kubeconfig"} {
		t.Run(kind, func(t *testing.T) {
			h, mux := testUploadHandler(t)
			data := testZip(t)
			names := []string{"example.zip"}
			parts := [][]byte{data}
			if kind == "split" {
				mid := len(data) / 2
				names = []string{"example.zip.parta", "example.zip.partb"}
				parts = [][]byte{data[:mid], data[mid:]}
			}
			if kind == "kubeconfig" {
				names = []string{"example.yaml"}
				parts = [][]byte{[]byte("apiVersion: v1\nkind: Config\nclusters:\n- name: example\n  cluster:\n    server: https://example.com\n")}
			}
			var metadata []resumableFile
			for i, part := range parts {
				metadata = append(metadata, resumableFile{Name: names[i], Size: int64(len(part)), SHA256: testDigest(part)})
			}
			session := testCreateUpload(t, mux, metadata)
			for i, part := range parts {
				path := fmt.Sprintf("/api/workspaces/example/uploads/%s/files/%d/chunks/0", session.ID, i)
				rec := testRequest(mux, "PUT", path, part, testDigest(part))
				if rec.Code != 200 {
					t.Fatalf("put: %d %s", rec.Code, rec.Body)
				}
			}
			sessionPtr, err := h.uploadStorage.Load(session.ID)
			if err != nil {
				t.Fatal(err)
			}
			id, err := h.ImportResumableUpload(sessionPtr)
			if err != nil {
				t.Fatal(err)
			}
			restarted := testRestartHandler(t, h)
			again, err := restarted.ImportResumableUpload(sessionPtr)
			if err != nil || again != id {
				t.Fatalf("retry = %q, %v", again, err)
			}

			ws, err := h.Store.GetWorkspace("example")
			if err != nil || len(ws.Versions) != 1 || ws.Versions[0].UploadSessionID != session.ID {
				t.Fatalf("versions = %+v, %v", ws, err)
			}
			if kind == "kubeconfig" && ws.Versions[0].Type != model.VersionTypeRuntime {
				t.Fatalf("type = %s", ws.Versions[0].Type)
			}
		})
	}
}

func TestResumableVersionOrderFollowsImport(t *testing.T) {
	h, mux := testUploadHandler(t)
	data := testZip(t)
	first := testCreateUpload(t, mux, []resumableFile{{Name: "first.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	second := testCreateUpload(t, mux, []resumableFile{{Name: "second.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	for _, s := range []uploadSession{first, second} {
		path := fmt.Sprintf("/api/workspaces/example/uploads/%s/files/0/chunks/0", s.ID)
		if rec := testRequest(mux, "PUT", path, data, testDigest(data)); rec.Code != 200 {
			t.Fatalf("put: %d %s", rec.Code, rec.Body)
		}
	}
	for i, s := range []uploadSession{second, first} {
		saved, err := h.uploadStorage.Load(s.ID)
		if err != nil {
			t.Fatal(err)
		}
		id, err := h.ImportResumableUpload(saved)
		if err != nil || id != fmt.Sprintf("v%d", i+1) {
			t.Fatalf("import = %q, %v", id, err)
		}
	}
}

func TestResumableRejectsFileChecksumMismatch(t *testing.T) {
	h, mux := testUploadHandler(t)
	data := testZip(t)
	session := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: strings.Repeat("0", 64)}})
	path := fmt.Sprintf("/api/workspaces/example/uploads/%s/files/0/chunks/0", session.ID)
	if rec := testRequest(mux, "PUT", path, data, testDigest(data)); rec.Code != 200 {
		t.Fatalf("put: %d %s", rec.Code, rec.Body)
	}
	saved, err := h.uploadStorage.Load(session.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.ImportResumableUpload(saved); err == nil {
		t.Fatal("import accepted a mismatched full-file checksum")
	}
	ws, err := h.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 0 {
		t.Fatalf("versions = %+v, %v", ws, err)
	}
}

func TestResumableLimitsAndExpiry(t *testing.T) {
	h, mux := testUploadHandler(t)
	bad := []byte(`{"files":[{"name":"../example.zip","size":1,"sha256":"` + strings.Repeat("0", 64) + `"}]}`)
	if rec := testRequest(mux, "POST", "/api/workspaces/example/uploads", bad, ""); rec.Code != 400 {
		t.Fatalf("invalid name: %d", rec.Code)
	}
	tooBig := []byte(fmt.Sprintf(`{"files":[{"name":"example.zip","size":%d,"sha256":"%s"}]}`, maxUploadRequestBytes+1, strings.Repeat("0", 64)))
	if rec := testRequest(mux, "POST", "/api/workspaces/example/uploads", tooBig, ""); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized upload: %d", rec.Code)
	}
	session := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: 1, SHA256: testDigest([]byte("x"))}})
	session.ExpiresAt = time.Now().Add(-time.Hour)
	if err := h.uploadStorage.Save(&session); err != nil {
		t.Fatal(err)
	}
	orphan := filepath.Join(h.DataDir, "workspaces", "example", "v42")
	if err := os.MkdirAll(orphan, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(orphan, ".upload-session"), []byte(session.ID), 0600); err != nil {
		t.Fatal(err)
	}
	h.uploadJobs = map[string]bool{session.ID: true}
	if err := h.CleanupUploads(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(h.uploadStorage.Dir(session.ID)); err != nil {
		t.Fatalf("active session removed: %v", err)
	}
	delete(h.uploadJobs, session.ID)
	if err := h.CleanupUploads(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(h.uploadStorage.Dir(session.ID)); !os.IsNotExist(err) {
		t.Fatalf("expired session remains: %v", err)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphaned version remains: %v", err)
	}
}

func TestResumableSessionQuotas(t *testing.T) {
	_, mux := testUploadHandler(t)
	files := []resumableFile{{Name: "example.zip", Size: 1, SHA256: testDigest([]byte("x"))}}
	for i := 0; i < service.UploadMaxSessions; i++ {
		testCreateUpload(t, mux, files)
	}
	body, err := json.Marshal(struct {
		Files []resumableFile `json:"files"`
	}{files})
	if err != nil {
		t.Fatal(err)
	}
	if rec := testRequest(mux, "POST", "/api/workspaces/example/uploads", body, ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("session quota: %d %s", rec.Code, rec.Body)
	}
	_, mux = testUploadHandler(t)
	large := []resumableFile{{Name: "example.zip", Size: maxUploadRequestBytes, SHA256: strings.Repeat("0", 64)}}
	testCreateUpload(t, mux, large)
	testCreateUpload(t, mux, large)
	if rec := testRequest(mux, "POST", "/api/workspaces/example/uploads", body, ""); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("byte quota: %d %s", rec.Code, rec.Body)
	}
}
func TestResumableProcessHelper(t *testing.T) {
	dir := os.Getenv("SIM_UPLOAD_TEST_DIR")
	if dir == "" {
		return
	}
	st, err := jsonstore.NewJSONStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetWorkspace("example"); os.IsNotExist(err) {
		if err := st.CreateWorkspace(model.Workspace{Name: "example"}); err != nil {
			t.Fatal(err)
		}
	} else if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(&service.Service{Store: st, DataDir: dir, UserKey: "user-1"})
	if id := os.Getenv("SIM_UPLOAD_TEST_COMMIT"); id != "" {
		s, err := h.uploadStorage.Load(id)
		if err != nil {
			t.Fatal(err)
		}
		s.State = "processing"
		if err := h.uploadStorage.Save(s); err != nil {
			t.Fatal(err)
		}
		if _, err := h.ImportResumableUpload(s); err != nil {
			t.Fatal(err)
		}
		fmt.Println("committed")
		for {
			time.Sleep(time.Hour)
		}
	}
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	fmt.Println(server.URL)
	for {
		time.Sleep(time.Hour)
	}
}

func testStartUploadProcess(t *testing.T, dir, id string) (*exec.Cmd, string) {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(executable, "-test.run=^TestResumableProcessHelper$")
	cmd.Env = append(os.Environ(), "SIM_UPLOAD_TEST_DIR="+dir, "SIM_UPLOAD_TEST_COMMIT="+id)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	})
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("start helper: %v", err)
	}
	return cmd, strings.TrimSpace(line)
}

func testStopUploadProcess(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
}

func TestResumableSurvivesProcessRestart(t *testing.T) {
	dir := t.TempDir()
	data := testZip(t)
	first, address := testStartUploadProcess(t, dir, "")
	metadata, err := json.Marshal(struct {
		Files []resumableFile `json:"files"`
	}{
		[]resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: testDigest(data)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Post(address+"/api/workspaces/example/uploads", "application/json", bytes.NewReader(metadata))
	if err != nil {
		t.Fatal(err)
	}
	var session uploadSession
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("create status: %d", response.StatusCode)
	}
	if err := json.NewDecoder(response.Body).Decode(&session); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	path := "/api/workspaces/example/uploads/" + session.ID
	req, err := http.NewRequest("PUT", address+path+"/files/0/chunks/0", bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Chunk-SHA256", testDigest(data))
	response, err = client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("chunk status: %d", response.StatusCode)
	}
	testStopUploadProcess(t, first)

	second, address := testStartUploadProcess(t, dir, "")
	response, err = client.Get(address + path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewDecoder(response.Body).Decode(&session); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if session.SavedBytes != int64(len(data)) {
		t.Fatalf("saved bytes after restart = %d", session.SavedBytes)
	}
	testStopUploadProcess(t, second)

	commit, marker := testStartUploadProcess(t, dir, session.ID)
	if marker != "committed" {
		t.Fatalf("commit helper: %q", marker)
	}
	testStopUploadProcess(t, commit)
	third, address := testStartUploadProcess(t, dir, "")
	defer testStopUploadProcess(t, third)
	deadline := time.Now().Add(10 * time.Second)
	for {
		response, err = client.Get(address + path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.NewDecoder(response.Body).Decode(&session); err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if session.State == "failed" {
			t.Fatalf("recovered import failed: %s", session.Error)
		}
		if session.State == "complete" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("import did not recover")
		}
		time.Sleep(10 * time.Millisecond)
	}
	store, err := jsonstore.NewJSONStore(filepath.Join(dir, "data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ws, err := store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 || ws.Versions[0].UploadSessionID != session.ID {
		t.Fatalf("versions after restart: %+v, %v", ws, err)
	}
}

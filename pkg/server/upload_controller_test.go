package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
	"github.com/Yu-Jack/sim-gui/pkg/controller"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	crdstore "github.com/Yu-Jack/sim-gui/pkg/server/store/crd"
	"github.com/rancher/wrangler/v3/pkg/generic"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
)

type testUploadController struct {
	handler generic.ObjectHandler[*v1alpha1.UploadSession]
}

func (c *testUploadController) OnChange(_ context.Context, _ string, handler generic.ObjectHandler[*v1alpha1.UploadSession]) {
	c.handler = handler
}

func (c *testUploadController) EnqueueAfter(_, _ string, _ time.Duration) {}

func (c *testUploadController) Update(*v1alpha1.UploadSession) (*v1alpha1.UploadSession, error) {
	return nil, fmt.Errorf("unexpected progress update")
}

func TestUploadControllerImportsPersistedIntent(t *testing.T) {
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		crdstore.UploadGVR:    "UploadSessionList",
		crdstore.WorkspaceGVR: "WorkspaceList",
	})
	root := t.TempDir()
	state := newCRDStateBackend(root, client, "default")
	store, err := state.openStore("local")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateWorkspace(model.Workspace{Name: "example"}); err != nil {
		t.Fatal(err)
	}
	users := &userHandlers{
		handlers: make(map[string]http.Handler), root: root,
		base:     &service.Service{UploadStates: state.uploads, UploadHolder: "pod-1"},
		identity: &identityResolver{mode: "local"}, openStore: state.openStore,
	}
	handler, err := users.handler("local")
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path string, body []byte, digest string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		if digest != "" {
			req.Header.Set("X-Chunk-SHA256", digest)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	data := []byte("apiVersion: v1\nkind: Config\nclusters:\n- name: example\n  cluster:\n    server: https://example.com\n")
	hash := sha256.Sum256(data)
	digest := hex.EncodeToString(hash[:])
	manifest, err := json.Marshal(struct {
		Files []service.UploadFile `json:"files"`
	}{Files: []service.UploadFile{{Name: "config.kubeconfig", Size: int64(len(data)), SHA256: digest}}})
	if err != nil {
		t.Fatal(err)
	}
	rec := request("POST", "/api/workspaces/example/uploads", manifest, "")
	if rec.Code != http.StatusCreated {
		t.Fatalf("create upload: %d %s", rec.Code, rec.Body)
	}
	var upload service.UploadSession
	if err := json.Unmarshal(rec.Body.Bytes(), &upload); err != nil {
		t.Fatal(err)
	}
	uploadDir := filepath.Join(root, "uploads", upload.ID)
	if _, err := os.Stat(filepath.Join(uploadDir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("CRD-backed upload wrote a manifest: %v", err)
	}
	stored, err := state.uploads.Get("local", upload.ID)
	if err != nil || stored.ChunkSize != service.UploadChunkSize ||
		len(stored.Files) != 1 || stored.Files[0].Name != "config.kubeconfig" {
		t.Fatalf("upload metadata not stored in CRD: %+v, %v", stored, err)
	}
	path := fmt.Sprintf("/api/workspaces/example/uploads/%s", upload.ID)
	rec = request("PUT", path+"/files/0/chunks/0", data, digest)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload chunk: %d %s", rec.Code, rec.Body)
	}
	rec = request("POST", path+"/complete", nil, "")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("complete upload: %d %s", rec.Code, rec.Body)
	}
	obj, err := client.Resource(crdstore.UploadGVR).Namespace("default").Get(context.Background(), "upload-"+upload.ID, metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var typed v1alpha1.UploadSession
	if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &typed); err != nil {
		t.Fatal(err)
	}
	uploadController := &testUploadController{}
	controller.NewUpload(uploadController, "default", root, users.reconcileUpload).Register(context.Background())
	if _, err := uploadController.handler("", &typed); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, err := state.uploads.Get("local", upload.ID)
		if err != nil {
			t.Fatal(err)
		}
		if st.State == "failed" {
			t.Fatalf("controller import failed: %s", st.Error)
		}
		if st.State == "complete" {
			if st.VersionID != "v1" || st.Chunks["0-0"] != digest {
				t.Fatalf("completed metadata not stored in CRD: %+v", st)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("controller did not complete import")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ws, err := store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 || ws.Versions[0].UploadSessionID != upload.ID {
		t.Fatalf("unexpected workspace versions: %+v, %v", ws, err)
	}
	if _, err := os.Stat(filepath.Join(uploadDir, "manifest.json")); !os.IsNotExist(err) {
		t.Fatalf("CRD-backed completed upload retained a manifest: %v", err)
	}
	rec = request("GET", path, nil, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("get completed upload: %d %s", rec.Code, rec.Body)
	}
	var completed service.UploadSession
	if err := json.Unmarshal(rec.Body.Bytes(), &completed); err != nil {
		t.Fatal(err)
	}
	if completed.State != "complete" || completed.VersionID != "v1" || completed.Files[0].Name != "config.kubeconfig" {
		t.Fatalf("completed upload metadata not readable from CRD: %+v", completed)
	}
}

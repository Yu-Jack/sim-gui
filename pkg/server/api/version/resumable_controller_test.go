package version

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	crdstore "github.com/Yu-Jack/sim-gui/pkg/server/store/crd"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"
)

func controllerUploadHandler(t *testing.T) (*Handler, *http.ServeMux) {
	t.Helper()
	h, _ := testUploadHandler(t)
	client := fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(), map[schema.GroupVersionResource]string{
		crdstore.UploadGVR: "UploadSessionList",
	})
	h.UploadStates = crdstore.NewUploads(client, "default")
	h.UploadHolder = "pod-1"
	h = NewHandler(h.Service)
	mux := http.NewServeMux()
	h.RegisterRoutes(mux)
	return h, mux
}

func TestCRDImportWaitsForController(t *testing.T) {
	h, mux := controllerUploadHandler(t)
	data := []byte("apiVersion: v1\nkind: Config\nclusters:\n- name: example\n  cluster:\n    server: https://example.com\n")
	s := testCreateUpload(t, mux, []resumableFile{{Name: "config.kubeconfig", Size: int64(len(data)), SHA256: testDigest(data)}})
	path := fmt.Sprintf("/api/workspaces/example/uploads/%s", s.ID)
	if rec := testRequest(mux, "PUT", path+"/files/0/chunks/0", data, testDigest(data)); rec.Code != http.StatusOK {
		t.Fatalf("chunk: %d %s", rec.Code, rec.Body)
	}
	if rec := testRequest(mux, "POST", path+"/complete", nil, ""); rec.Code != http.StatusAccepted {
		t.Fatalf("complete: %d %s", rec.Code, rec.Body)
	}
	if rec := testRequest(mux, "GET", path, nil, ""); rec.Code != http.StatusOK {
		t.Fatalf("get: %d %s", rec.Code, rec.Body)
	}
	if rec := testRequest(mux, "DELETE", path, nil, ""); rec.Code != http.StatusConflict {
		t.Fatalf("delete processing: %d %s", rec.Code, rec.Body)
	}
	h.uploadMu.Lock()
	running := h.uploadJobs[s.ID]
	h.uploadMu.Unlock()
	if running {
		t.Fatal("request started import before controller")
	}
	if err := h.ReconcileUpload(s.ID); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, err := h.UploadStates.Get(h.UserKey, s.ID)
		if err != nil {
			t.Fatal(err)
		}
		if st.State == "failed" {
			t.Fatalf("import failed: %s", st.Error)
		}
		if st.State == "complete" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("controller import did not complete")
		}
		time.Sleep(10 * time.Millisecond)
	}
	ws, err := h.Store.GetWorkspace("example")
	if err != nil || len(ws.Versions) != 1 || ws.Versions[0].UploadSessionID != s.ID {
		t.Fatalf("unexpected workspace versions: %+v, %v", ws, err)
	}
}

func TestCRDInterruptedImportFailsInsteadOfTakingOver(t *testing.T) {
	h, mux := controllerUploadHandler(t)
	data := []byte("example")
	s := testCreateUpload(t, mux, []resumableFile{{Name: "example.zip", Size: int64(len(data)), SHA256: testDigest(data)}})
	if err := h.UploadStates.Update(h.UserKey, s.ID, func(st *service.UploadState) error {
		st.State = "processing"
		st.ImportHolder = "old-pod"
		st.ImportHeartbeatAt = time.Now()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.ReconcileUpload(s.ID); err != nil {
		t.Fatal(err)
	}
	st, err := h.UploadStates.Get(h.UserKey, s.ID)
	if err != nil || st.State != "processing" || st.ImportHolder != "old-pod" {
		t.Fatalf("live import = %+v, %v", st, err)
	}
	if err := h.UploadStates.Update(h.UserKey, s.ID, func(st *service.UploadState) error {
		st.ImportHeartbeatAt = time.Now().Add(-2 * service.UploadClaimTTL)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.ReconcileUpload(s.ID); err != nil {
		t.Fatal(err)
	}
	st, err = h.UploadStates.Get(h.UserKey, s.ID)
	if err != nil || st.State != "failed" || !strings.Contains(st.Error, "uploading again") {
		t.Fatalf("interrupted import = %+v, %v", st, err)
	}
}

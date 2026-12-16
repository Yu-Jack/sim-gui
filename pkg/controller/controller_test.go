package controller

import (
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
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
)

func TestWranglerControllerReconcilesInitialList(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "users", "github-1")
	if err := os.MkdirAll(filepath.Join(root, "uploads"), 0700); err != nil {
		t.Fatal(err)
	}

	data := []byte("example")
	digest := sha256.Sum256(data)
	session, err := service.NewUploadStorage(root, "github-1").Create("example", []service.UploadFile{{
		Name: "example.zip", Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:]),
	}}, int64(len(data)), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	obj := &v1alpha1.UploadSession{
		TypeMeta:   metav1.TypeMeta{APIVersion: "sim-gui.io/v1alpha1", Kind: "UploadSession"},
		ObjectMeta: metav1.ObjectMeta{Name: "upload-" + session.ID, Namespace: "default", ResourceVersion: "1"},
		Spec:       v1alpha1.UploadSessionSpec{Owner: "github-1", Workspace: "example"},
		Status:     v1alpha1.UploadSessionStatus{State: "processing"},
	}
	watchReady := make(chan struct{}, 1)
	watchEvents := make(chan *v1alpha1.UploadSession, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/version" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"major":"1","minor":"30"}`)
			return
		}
		switch r.URL.Path {
		case "/api":
			_, _ = fmt.Fprint(w, `{"kind":"APIVersions","versions":["v1"]}`)
			return
		case "/apis":
			_, _ = fmt.Fprint(w, `{"kind":"APIGroupList","groups":[{"name":"sim-gui.io","versions":[{"groupVersion":"sim-gui.io/v1alpha1","version":"v1alpha1"}],"preferredVersion":{"groupVersion":"sim-gui.io/v1alpha1","version":"v1alpha1"}}]}`)
			return
		case "/apis/sim-gui.io/v1alpha1":
			_, _ = fmt.Fprint(w, `{"kind":"APIResourceList","groupVersion":"sim-gui.io/v1alpha1","resources":[{"name":"uploadsessions","singularName":"uploadsession","namespaced":true,"kind":"UploadSession","verbs":["get","list","watch","update"]}]}`)
			return
		}
		if r.URL.Path != "/apis/sim-gui.io/v1alpha1/namespaces/default/uploadsessions" {
			http.Error(w, "not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("watch") == "true" {
			if r.URL.Query().Get("sendInitialEvents") == "true" {
				if err := json.NewEncoder(w).Encode(map[string]any{"type": "ADDED", "object": obj}); err != nil {
					return
				}
				if _, err := fmt.Fprintln(w, `{"type":"BOOKMARK","object":{"apiVersion":"sim-gui.io/v1alpha1","kind":"UploadSession","metadata":{"resourceVersion":"1","annotations":{"k8s.io/initial-events-end":"true"}}}}`); err != nil {
					return
				}
			}
			w.(http.Flusher).Flush()
			select {
			case watchReady <- struct{}{}:
			default:
			}
			for {
				select {
				case changed := <-watchEvents:
					if err := json.NewEncoder(w).Encode(map[string]any{"type": "MODIFIED", "object": changed}); err != nil {
						return
					}
					w.(http.Flusher).Flush()
				case <-r.Context().Done():
					return
				}
			}
		}
		_ = json.NewEncoder(w).Encode(v1alpha1.UploadSessionList{
			TypeMeta: metav1.TypeMeta{APIVersion: "sim-gui.io/v1alpha1", Kind: "UploadSessionList"},
			ListMeta: metav1.ListMeta{ResourceVersion: "1"},
			Items:    []v1alpha1.UploadSession{*obj},
		})
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	dispatched := make(chan string, 2)
	result := make(chan error, 1)
	go func() {
		result <- Run(ctx, &rest.Config{Host: server.URL}, "default", dir, func(_ context.Context, owner, id string) error {
			select {
			case dispatched <- owner + "/" + id:
			default:
			}
			return nil
		})
	}()
	defer cancel()
	select {
	case got := <-dispatched:
		if got != "github-1/"+session.ID {
			t.Fatalf("unexpected dispatch %q", got)
		}
	case err := <-result:
		t.Fatalf("controller stopped before dispatch: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("controller did not reconcile the initial list")
	}
	start := time.Now()
	select {
	case <-dispatched:
		if elapsed := time.Since(start); elapsed < 8*time.Second {
			t.Fatalf("periodic reconcile ran too early: %s", elapsed)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("controller did not requeue the active upload")
	}
	select {
	case <-watchReady:
	case <-time.After(5 * time.Second):
		t.Fatal("controller did not establish a watch")
	}
	changed := obj.DeepCopy()
	changed.ResourceVersion = "2"
	watchEvents <- changed
	select {
	case <-dispatched:
	case <-time.After(5 * time.Second):
		t.Fatal("controller did not reconcile the watch event")
	}
	cancel()
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("controller did not stop")
	}
}

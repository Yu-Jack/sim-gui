package controller

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/rancher/wrangler/v3/pkg/generic"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type testUploadController struct {
	object   *v1alpha1.UploadSession
	handler  generic.ObjectHandler[*v1alpha1.UploadSession]
	updates  int
	requeues int
}

func (c *testUploadController) OnChange(_ context.Context, _ string, handler generic.ObjectHandler[*v1alpha1.UploadSession]) {
	c.handler = handler
}

func (c *testUploadController) EnqueueAfter(_, _ string, delay time.Duration) {
	if delay != scanInterval {
		panic("unexpected scan interval")
	}
	c.requeues++
}

func (c *testUploadController) Update(obj *v1alpha1.UploadSession) (*v1alpha1.UploadSession, error) {
	if obj.ResourceVersion != c.object.ResourceVersion {
		return nil, apierrors.NewConflict(v1alpha1.UploadSessionResource.GroupResource(), obj.Name, fmt.Errorf("stale resource version"))
	}
	c.updates++
	c.object = obj.DeepCopy()
	return c.object.DeepCopy(), nil
}

func TestUploadReconcilesProgress(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "users", "github-1")
	if err := os.MkdirAll(filepath.Join(root, "uploads"), 0700); err != nil {
		t.Fatal(err)
	}
	storage := service.NewUploadStorage(root, "github-1")
	data := []byte("example")
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	session, err := storage.Create("example", []service.UploadFile{{Name: "example.zip", Size: int64(len(data)), SHA256: digest}}, int64(len(data)), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage.Dir(session.ID), "chunk-0-0-"+digest), data, 0600); err != nil {
		t.Fatal(err)
	}
	client := &testUploadController{object: &v1alpha1.UploadSession{
		ObjectMeta: metav1.ObjectMeta{Name: "upload-" + session.ID, Namespace: "default", ResourceVersion: "1"},
		Spec: v1alpha1.UploadSessionSpec{
			Owner: "github-1", Workspace: "example", ChunkSize: service.UploadChunkSize,
			Files: []v1alpha1.UploadSessionFile{{Name: "example.zip", Size: int64(len(data)), SHA256: digest}},
		},
		Status: v1alpha1.UploadSessionStatus{State: "uploading", Error: "existing"},
	}}
	NewUpload(client, "default", dir, nil).Register(context.Background())
	cached := client.object.DeepCopy()
	got, err := client.handler("", cached)
	if err != nil || got.Status.ObservedChunks != 1 || got.Status.ObservedSavedBytes != int64(len(data)) || got.Status.Error != "existing" {
		t.Fatalf("unexpected status: %+v, %v", got, err)
	}
	if cached.Status.ObservedChunks != 0 {
		t.Fatal("informer cache object was mutated")
	}
	if _, err := client.handler("", got); err != nil || client.updates != 1 || client.requeues != 2 {
		t.Fatalf("unchanged status updated or not requeued: updates=%d requeues=%d err=%v", client.updates, client.requeues, err)
	}
	conflict := filepath.Join(storage.Dir(session.ID), "chunk-0-0-"+fmt.Sprintf("%064d", 0))
	if err := os.WriteFile(conflict, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := client.handler("", got); err == nil {
		t.Fatal("conflicting chunks accepted")
	}
	if err := os.Remove(conflict); err != nil {
		t.Fatal(err)
	}
	stale := got.DeepCopy()
	stale.Status.ObservedChunks = 0
	client.object.Status.State = "processing"
	client.object.ResourceVersion = "2"
	if _, err := client.handler("", stale); !apierrors.IsConflict(err) {
		t.Fatalf("stale update error = %v", err)
	}
	if client.object.Status.State != "processing" {
		t.Fatal("concurrent state overwritten")
	}
}

func TestUploadDispatchesPersistedImport(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "users", "github-1")
	if err := os.MkdirAll(filepath.Join(root, "uploads"), 0700); err != nil {
		t.Fatal(err)
	}
	storage := service.NewUploadStorage(root, "github-1")
	data := []byte("example")
	digest := sha256.Sum256(data)
	session, err := storage.Create("example", []service.UploadFile{{Name: "example.zip", Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:])}}, int64(len(data)), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	obj := &v1alpha1.UploadSession{
		ObjectMeta: metav1.ObjectMeta{Name: "upload-" + session.ID, Namespace: "default"},
		Spec:       v1alpha1.UploadSessionSpec{Owner: "github-1", Workspace: "example"},
		Status:     v1alpha1.UploadSessionStatus{State: "processing"},
	}
	client := &testUploadController{}
	calls := 0
	NewUpload(client, "default", dir, func(_ context.Context, owner, id string) error {
		calls++
		if owner != "github-1" || id != session.ID {
			t.Fatalf("unexpected import identity %q %q", owner, id)
		}
		return nil
	}).Register(context.Background())
	if _, err := client.handler("", obj); err != nil || calls != 1 || client.requeues != 1 {
		t.Fatalf("import dispatch: calls=%d err=%v", calls, err)
	}
	obj.Spec.Workspace = "../other"
	if _, err := client.handler("", obj); err == nil || calls != 1 {
		t.Fatal("invalid workspace was dispatched")
	}
	obj.Spec.Owner = "../example"
	if _, err := client.handler("", obj); err == nil {
		t.Fatal("unsafe owner accepted")
	}
	if _, err := client.handler("", nil); err != nil {
		t.Fatal(err)
	}
}

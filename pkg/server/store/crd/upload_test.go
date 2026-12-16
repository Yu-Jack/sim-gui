package crdstore

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic/fake"

	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

func TestUploadUpdatePreservesControllerObservation(t *testing.T) {
	client := newUploadClient()
	u := NewUploads(client, "default")
	st := service.UploadState{
		ID: uploadID('a'), Owner: "user-a", Workspace: "example", State: "uploading",
		Files:  []service.UploadFile{{Name: "bundle.zip", Size: 42, SHA256: uploadID('b')}},
		Chunks: map[string]string{"0-0": uploadID('c')}, ChunkSize: 64, SavedBytes: 42,
		Import: &service.UploadImportOptions{AutoStart: true, WaitReady: true},
	}
	if err := u.Create(st); err != nil {
		t.Fatal(err)
	}
	obj, err := u.resource().Get(context.Background(), uploadObjectName(st.ID), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if err := unstructured.SetNestedField(obj.Object, int64(42), "status", "observedSavedBytes"); err != nil {
		t.Fatal(err)
	}
	if _, err := u.resource().Update(context.Background(), obj, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := u.Update("user-a", st.ID, func(st *service.UploadState) error {
		st.State = "processing"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	obj, err = u.resource().Get(context.Background(), uploadObjectName(st.ID), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	value, _, err := unstructured.NestedInt64(obj.Object, "status", "observedSavedBytes")
	if err != nil || value != 42 {
		t.Fatalf("observation lost: %v, %v", value, err)
	}
}

func newUploadClient() *fake.FakeDynamicClient {
	return fake.NewSimpleDynamicClientWithCustomListKinds(runtime.NewScheme(),
		map[schema.GroupVersionResource]string{UploadGVR: "UploadSessionList"})
}

func uploadID(c byte) string {
	id := make([]byte, 64)
	for i := range id {
		id[i] = c
	}
	return string(id)
}

func TestUploadStateLifecycle(t *testing.T) {
	u := NewUploads(newUploadClient(), "default")
	expires := time.Date(2026, 1, 10, 8, 0, 0, 123456789, time.UTC)
	st := service.UploadState{
		ID: uploadID('a'), Owner: "user-a", Workspace: "web", Mode: "mcp", TotalBytes: 42,
		State: "uploading", ExpiresAt: expires, ChunkSize: 64, SavedBytes: 42,
		Files:  []service.UploadFile{{Name: "bundle.zip", Size: 42, SHA256: uploadID('b')}},
		Chunks: map[string]string{"0-0": uploadID('c')},
		Import: &service.UploadImportOptions{AutoStart: true},
	}
	if err := u.Create(st); err != nil {
		t.Fatal(err)
	}
	if err := u.Create(st); !errors.Is(err, os.ErrExist) {
		t.Fatalf("duplicate create error = %v", err)
	}
	got, err := u.Get("user-a", st.ID)
	if err != nil || got.Workspace != "web" || got.Mode != "mcp" || got.TotalBytes != 42 ||
		got.ChunkSize != 64 || got.SavedBytes != 42 || got.Files[0].Name != "bundle.zip" ||
		got.Chunks["0-0"] != uploadID('c') || got.Import == nil || !got.Import.AutoStart ||
		!got.ExpiresAt.Equal(expires) {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if _, err := u.Get("user-b", st.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("another owner read the session: %v", err)
	}
	if err := u.Update("user-b", st.ID, func(*service.UploadState) error { return nil }); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("another owner updated the session: %v", err)
	}

	heartbeat := time.Now().UTC()
	if err := u.Update("user-a", st.ID, func(s *service.UploadState) error {
		s.State, s.ImportHolder, s.ImportHeartbeatAt = "processing", "pod-a", heartbeat
		s.Result = &service.ImportBundlesResult{
			Workspace: "web", Versions: []service.ImportedVersionResult{{
				VersionID: "v1", BundleName: "bundle.zip", SourceFiles: []string{"bundle.zip"},
			}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, _ = u.Get("user-a", st.ID)
	if got.State != "processing" || got.ImportHolder != "pod-a" || !got.ImportHeartbeatAt.Equal(heartbeat) ||
		got.Workspace != "web" || got.Result == nil || got.Result.Versions[0].VersionID != "v1" {
		t.Fatalf("after update = %+v", got)
	}

	want := errors.New("stop")
	if err := u.Update("user-a", st.ID, func(*service.UploadState) error { return want }); !errors.Is(err, want) {
		t.Fatalf("update error = %v", err)
	}

	if list, err := u.List("user-a"); err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if list, _ := u.List("user-b"); len(list) != 0 {
		t.Fatalf("another owner lists sessions: %v", list)
	}
	if err := u.Delete("user-b", st.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("another owner deleted the session: %v", err)
	}
	if err := u.Delete("user-a", st.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := u.Get("user-a", st.ID); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("deleted session: %v", err)
	}
}

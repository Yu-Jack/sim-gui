package crdstore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/retry"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
)

var UploadGVR = v1alpha1.UploadSessionResource

// Uploads keeps the shared state of resumable uploads in UploadSession
// resources. The owner recorded in each object's spec is what scopes access.
type Uploads struct {
	client    dynamic.Interface
	namespace string
}

func NewUploads(client dynamic.Interface, namespace string) *Uploads {
	return &Uploads{client: client, namespace: namespace}
}

func (u *Uploads) resource() dynamic.ResourceInterface {
	return u.client.Resource(UploadGVR).Namespace(u.namespace)
}

func uploadObjectName(id string) string { return "upload-" + id }

func formatOptionalTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return formatTime(t)
}

func uploadObject(st service.UploadState) (*unstructured.Unstructured, error) {
	spec, err := toUnstructured(uploadSpec(st))
	if err != nil {
		return nil, err
	}
	status, err := toUnstructured(uploadStatus(st))
	if err != nil {
		return nil, err
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": spec, "status": status}}
	obj.SetAPIVersion(v1alpha1.GroupName + "/" + v1alpha1.Version)
	obj.SetKind("UploadSession")
	obj.SetName(uploadObjectName(st.ID))
	obj.SetLabels(map[string]string{ownerLabel: ownerHash(st.Owner)})
	return obj, nil
}

func uploadSpec(st service.UploadState) v1alpha1.UploadSessionSpec {
	spec := v1alpha1.UploadSessionSpec{
		Owner: st.Owner, Workspace: st.Workspace, Mode: st.Mode, TotalBytes: st.TotalBytes,
		ChunkSize: st.ChunkSize, Files: make([]v1alpha1.UploadSessionFile, len(st.Files)),
	}
	for i, file := range st.Files {
		spec.Files[i] = v1alpha1.UploadSessionFile{
			Name: file.Name, Size: file.Size, SHA256: file.SHA256, Group: file.Group, Mtime: file.Mtime,
		}
	}
	if st.Import != nil {
		spec.Import = &v1alpha1.UploadSessionImportOptions{
			AutoStart: st.Import.AutoStart, WaitReady: st.Import.WaitReady,
		}
	}
	return spec
}

func uploadStatus(st service.UploadState) v1alpha1.UploadSessionStatus {
	status := v1alpha1.UploadSessionStatus{
		State: st.State, Error: st.Error, VersionID: st.VersionID, ExpiresAt: formatOptionalTime(st.ExpiresAt),
		ImportHolder: st.ImportHolder, ImportHeartbeatAt: formatOptionalTime(st.ImportHeartbeatAt),
		SavedBytes: st.SavedBytes, Chunks: st.Chunks,
	}
	if st.Result != nil {
		result := &v1alpha1.UploadSessionImportResult{
			Workspace: st.Result.Workspace, CreatedWorkspace: st.Result.CreatedWorkspace,
			Versions: make([]v1alpha1.UploadSessionImportedVersion, len(st.Result.Versions)),
		}
		for i, version := range st.Result.Versions {
			result.Versions[i] = v1alpha1.UploadSessionImportedVersion{
				VersionID: version.VersionID, Type: version.Type, BundleName: version.BundleName,
				SourceFiles: append([]string(nil), version.SourceFiles...), Timestamp: version.Timestamp,
				TimestampSource: version.TimestampSource, Started: version.Started, Ready: version.Ready,
				StartError: version.StartError, WaitError: version.WaitError,
			}
		}
		status.Result = result
	}
	return status
}

// uploadState returns os.ErrNotExist for another owner's session.
func uploadState(obj *unstructured.Unstructured, owner string) (service.UploadState, error) {
	var spec v1alpha1.UploadSessionSpec
	var status v1alpha1.UploadSessionStatus
	for key, target := range map[string]any{"spec": &spec, "status": &status} {
		raw, err := json.Marshal(obj.Object[key])
		if err == nil {
			err = json.Unmarshal(raw, target)
		}
		if err != nil {
			return service.UploadState{}, fmt.Errorf("decode upload session %q: %w", obj.GetName(), err)
		}
	}
	if spec.Owner != owner {
		return service.UploadState{}, os.ErrNotExist
	}
	expires, err := parseTime(status.ExpiresAt)
	if err != nil {
		return service.UploadState{}, fmt.Errorf("decode upload session %q: %w", obj.GetName(), err)
	}
	heartbeat, err := parseTime(status.ImportHeartbeatAt)
	if err != nil {
		return service.UploadState{}, fmt.Errorf("decode upload session %q: %w", obj.GetName(), err)
	}
	state := service.UploadState{
		ID: obj.GetName()[len("upload-"):], Owner: spec.Owner, Workspace: spec.Workspace, Mode: spec.Mode, TotalBytes: spec.TotalBytes,
		State: status.State, Error: status.Error, VersionID: status.VersionID, ExpiresAt: expires,
		ImportHolder: status.ImportHolder, ImportHeartbeatAt: heartbeat,
		ChunkSize: spec.ChunkSize, SavedBytes: status.SavedBytes, Chunks: status.Chunks,
	}
	state.Files = make([]service.UploadFile, len(spec.Files))
	for i, file := range spec.Files {
		state.Files[i] = service.UploadFile{
			Name: file.Name, Size: file.Size, SHA256: file.SHA256, Group: file.Group, Mtime: file.Mtime,
		}
	}
	if spec.Import != nil {
		state.Import = &service.UploadImportOptions{AutoStart: spec.Import.AutoStart, WaitReady: spec.Import.WaitReady}
	}
	if status.Result != nil {
		result := &service.ImportBundlesResult{
			Workspace: status.Result.Workspace, CreatedWorkspace: status.Result.CreatedWorkspace,
			Versions: make([]service.ImportedVersionResult, len(status.Result.Versions)),
		}
		for i, version := range status.Result.Versions {
			result.Versions[i] = service.ImportedVersionResult{
				VersionID: version.VersionID, Type: version.Type, BundleName: version.BundleName,
				SourceFiles: append([]string(nil), version.SourceFiles...), Timestamp: version.Timestamp,
				TimestampSource: version.TimestampSource, Started: version.Started, Ready: version.Ready,
				StartError: version.StartError, WaitError: version.WaitError,
			}
		}
		state.Result = result
	}
	return state, nil
}

func (u *Uploads) Create(st service.UploadState) error {
	obj, err := uploadObject(st)
	if err != nil {
		return err
	}
	obj.SetNamespace(u.namespace)
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	_, err = u.resource().Create(ctx, obj, metav1.CreateOptions{})
	return mapError(err, "create upload session")
}

func (u *Uploads) Get(owner, id string) (service.UploadState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	obj, err := u.resource().Get(ctx, uploadObjectName(id), metav1.GetOptions{})
	if err != nil {
		return service.UploadState{}, mapError(err, "get upload session")
	}
	return uploadState(obj, owner)
}

func (u *Uploads) Update(owner, id string, fn func(*service.UploadState) error) error {
	var fnErr error
	err := retry.RetryOnConflict(conflictBackoff, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		obj, err := u.resource().Get(ctx, uploadObjectName(id), metav1.GetOptions{})
		if err != nil {
			return mapError(err, "get upload session")
		}
		st, err := uploadState(obj, owner)
		if err != nil {
			return err
		}
		if fnErr = fn(&st); fnErr != nil {
			return nil
		}
		spec, err := toUnstructured(uploadSpec(st))
		if err != nil {
			return err
		}
		obj.Object["spec"] = spec
		status, err := toUnstructured(uploadStatus(st))
		if err != nil {
			return err
		}
		current, found, err := unstructured.NestedMap(obj.Object, "status")
		if err != nil {
			return fmt.Errorf("read upload status: %w", err)
		}
		if !found {
			current = make(map[string]any)
		}
		for _, field := range []string{
			"state", "error", "versionID", "expiresAt", "importHolder", "importHeartbeatAt",
			"savedBytes", "chunks", "result",
		} {
			delete(current, field)
			if value, exists := status[field]; exists {
				current[field] = value
			}
		}
		obj.Object["status"] = current
		_, err = u.resource().Update(ctx, obj, metav1.UpdateOptions{})
		if apierrors.IsConflict(err) {
			return err
		}
		return mapError(err, "update upload session")
	})
	if fnErr != nil {
		return fnErr
	}
	return err
}

func (u *Uploads) List(owner string) ([]service.UploadState, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	list, err := u.resource().List(ctx, metav1.ListOptions{LabelSelector: ownerLabel + "=" + ownerHash(owner)})
	if err != nil {
		return nil, fmt.Errorf("list upload sessions: %w", err)
	}
	result := make([]service.UploadState, 0, len(list.Items))
	for i := range list.Items {
		st, err := uploadState(&list.Items[i], owner)
		if err == os.ErrNotExist {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, st)
	}
	return result, nil
}

func (u *Uploads) Delete(owner, id string) error {
	if _, err := u.Get(owner, id); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	return mapError(u.resource().Delete(ctx, uploadObjectName(id), metav1.DeleteOptions{}), "delete upload session")
}

var _ service.UploadStateStore = (*Uploads)(nil)

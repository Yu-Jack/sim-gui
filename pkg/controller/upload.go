// Package controller reconciles Kubernetes state for the CRD backend.
package controller

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
	"github.com/Yu-Jack/sim-gui/pkg/server/service"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
	"github.com/rancher/wrangler/v3/pkg/generic"
)

const scanInterval = 10 * time.Second

type UploadController interface {
	OnChange(context.Context, string, generic.ObjectHandler[*v1alpha1.UploadSession])
	EnqueueAfter(string, string, time.Duration)
	Update(*v1alpha1.UploadSession) (*v1alpha1.UploadSession, error)
}

// Upload reconciles advisory chunk progress and dispatches persisted imports.
type Upload struct {
	client    UploadController
	namespace string
	dataDir   string
	importJob func(context.Context, string, string) error
}

func NewUpload(client UploadController, namespace, dataDir string, importJob func(context.Context, string, string) error) *Upload {
	return &Upload{client: client, namespace: namespace, dataDir: dataDir, importJob: importJob}
}

func (c *Upload) Register(ctx context.Context) {
	c.client.OnChange(ctx, "upload-session", func(_ string, obj *v1alpha1.UploadSession) (*v1alpha1.UploadSession, error) {
		if obj == nil || obj.DeletionTimestamp != nil || ctx.Err() != nil {
			return obj, nil
		}
		if obj.Status.State == "uploading" || obj.Status.State == "processing" {
			defer c.client.EnqueueAfter(obj.Namespace, obj.Name, scanInterval)
		}
		return c.reconcile(ctx, obj)
	})
}

func (c *Upload) reconcile(ctx context.Context, obj *v1alpha1.UploadSession) (*v1alpha1.UploadSession, error) {
	name := obj.Name
	id := strings.TrimPrefix(name, "upload-")
	if name == id || !service.ValidUploadDigest(id) {
		return obj, fmt.Errorf("invalid session name")
	}
	owner := obj.Spec.Owner
	if owner != "local" && !validUser(owner) {
		return obj, fmt.Errorf("invalid session owner")
	}
	if obj.Namespace != c.namespace {
		return obj, fmt.Errorf("invalid session namespace")
	}
	state := obj.Status.State
	if state != "uploading" && state != "processing" {
		return obj, nil
	}
	if err := utils.ValidateWorkspaceName(obj.Spec.Workspace); err != nil {
		return obj, fmt.Errorf("invalid upload workspace: %w", err)
	}
	if state == "processing" {
		if c.importJob == nil {
			return obj, fmt.Errorf("import coordinator is not configured")
		}
		return obj, c.importJob(ctx, owner, id)
	}
	session := sessionFromObject(obj)
	if session.ChunkSize != service.UploadChunkSize || len(session.Files) == 0 {
		return obj, fmt.Errorf("invalid upload session metadata")
	}
	storage := service.NewUploadStorage(filepath.Join(c.dataDir, "users", owner), owner)
	entries, err := os.ReadDir(storage.Dir(id))
	if err != nil {
		return obj, fmt.Errorf("read chunks: %w", err)
	}
	seen := make(map[string]string)
	var count, saved int64
	for _, entry := range entries {
		filename := entry.Name()
		if !strings.HasPrefix(filename, "chunk-") {
			continue
		}
		var file, chunk int
		var digest string
		if _, err := fmt.Sscanf(filename, "chunk-%d-%d-%s", &file, &chunk, &digest); err != nil ||
			!service.ValidUploadDigest(digest) || filename != fmt.Sprintf("chunk-%d-%d-%s", file, chunk, digest) {
			return obj, fmt.Errorf("invalid chunk filename %q", filename)
		}
		size, ok := service.ExpectedUploadChunk(session, file, chunk)
		if !ok {
			return obj, fmt.Errorf("invalid chunk index %q", filename)
		}
		info, err := entry.Info()
		if err != nil {
			return obj, fmt.Errorf("inspect chunk %q: %w", filename, err)
		}
		if !info.Mode().IsRegular() || info.Size() != size {
			return obj, fmt.Errorf("invalid chunk size or type %q", filename)
		}
		key := service.UploadChunkKey(file, chunk)
		if old, exists := seen[key]; exists && old != digest {
			return obj, fmt.Errorf("conflicting chunk %s", key)
		}
		seen[key] = digest
		count++
		saved += size
	}
	if obj.Status.ObservedChunks == count && obj.Status.ObservedSavedBytes == saved {
		return obj, nil
	}
	updated := obj.DeepCopy()
	updated.Status.ObservedChunks = count
	updated.Status.ObservedSavedBytes = saved
	return c.client.Update(updated)
}

func sessionFromObject(obj *v1alpha1.UploadSession) *service.UploadSession {
	session := &service.UploadSession{
		ID: strings.TrimPrefix(obj.Name, "upload-"), Owner: obj.Spec.Owner, Workspace: obj.Spec.Workspace,
		Mode: obj.Spec.Mode, TotalBytes: obj.Spec.TotalBytes, ChunkSize: obj.Spec.ChunkSize,
		State: obj.Status.State, Error: obj.Status.Error, VersionID: obj.Status.VersionID,
		SavedBytes: obj.Status.SavedBytes, Chunks: make(map[string]string, len(obj.Status.Chunks)),
		Files: make([]service.UploadFile, len(obj.Spec.Files)),
	}
	for key, digest := range obj.Status.Chunks {
		session.Chunks[key] = digest
	}
	for i, file := range obj.Spec.Files {
		session.Files[i] = service.UploadFile{
			Name: file.Name, Size: file.Size, SHA256: file.SHA256, Group: file.Group, Mtime: file.Mtime,
		}
	}
	if obj.Spec.Import != nil {
		session.Import = &service.UploadImportOptions{
			AutoStart: obj.Spec.Import.AutoStart, WaitReady: obj.Spec.Import.WaitReady,
		}
	}
	if obj.Status.Result != nil {
		result := &service.ImportBundlesResult{
			Workspace: obj.Status.Result.Workspace, CreatedWorkspace: obj.Status.Result.CreatedWorkspace,
			Versions: make([]service.ImportedVersionResult, len(obj.Status.Result.Versions)),
		}
		for i, version := range obj.Status.Result.Versions {
			result.Versions[i] = service.ImportedVersionResult{
				VersionID: version.VersionID, Type: version.Type, BundleName: version.BundleName,
				SourceFiles: append([]string(nil), version.SourceFiles...), Timestamp: version.Timestamp,
				TimestampSource: version.TimestampSource, Started: version.Started, Ready: version.Ready,
				StartError: version.StartError, WaitError: version.WaitError,
			}
		}
		session.Result = result
	}
	return session
}

func validUser(user string) bool {
	if !strings.HasPrefix(user, "github-") {
		return false
	}
	id := strings.TrimPrefix(user, "github-")
	if id == "" || strings.Trim(id, "0123456789") != "" {
		return false
	}
	value, err := strconv.ParseUint(id, 10, 64)
	return err == nil && value != 0
}

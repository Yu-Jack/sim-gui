// Package crdstore persists sim-gui metadata as Kubernetes custom resources so
// that several server Pods share one authoritative copy. Bundles and extracted
// data stay on the shared volume.
package crdstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/util/retry"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

const (
	ownerLabel = "sim-gui.io/owner-hash"
	// requestTimeout bounds each Kubernetes call because Storage methods carry no context.
	requestTimeout = 15 * time.Second
)

// conflictBackoff allows many Pods to update one workspace; jitter keeps the
// retries from colliding again in lockstep.
var conflictBackoff = wait.Backoff{Steps: 12, Duration: 25 * time.Millisecond, Factor: 1.6, Jitter: 0.5}

var WorkspaceGVR = v1alpha1.WorkspaceResource

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func parseTime(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, value)
}

func toSpec(owner string, ws model.Workspace) v1alpha1.WorkspaceSpec {
	spec := v1alpha1.WorkspaceSpec{
		Owner: owner, Name: ws.Name, DisplayName: ws.DisplayName, CreatedAt: formatTime(ws.CreatedAt),
		Versions: make([]v1alpha1.WorkspaceVersion, 0, len(ws.Versions)),
	}
	for _, v := range ws.Versions {
		out := v1alpha1.WorkspaceVersion{
			ID: v.ID, Name: v.Name, Type: string(v.Type), CreatedAt: formatTime(v.CreatedAt),
			Path: v.Path, BundlePath: v.BundlePath, KubeconfigPath: v.KubeconfigPath,
			SupportBundleName: v.SupportBundleName, Ready: v.Ready, StartPhase: v.StartPhase,
			UploadSessionID: v.UploadSessionID,
		}
		if v.StartTime != nil {
			started := formatTime(*v.StartTime)
			out.StartTime = &started
		}
		spec.Versions = append(spec.Versions, out)
	}
	return spec
}

func fromSpec(spec v1alpha1.WorkspaceSpec) (*model.Workspace, error) {
	created, err := parseTime(spec.CreatedAt)
	if err != nil {
		return nil, err
	}
	ws := &model.Workspace{Name: spec.Name, DisplayName: spec.DisplayName, CreatedAt: created, Versions: make([]model.Version, 0, len(spec.Versions))}
	for _, v := range spec.Versions {
		versionCreated, err := parseTime(v.CreatedAt)
		if err != nil {
			return nil, err
		}
		out := model.Version{
			ID: v.ID, Name: v.Name, Type: model.VersionType(v.Type), CreatedAt: versionCreated,
			Path: v.Path, BundlePath: v.BundlePath, KubeconfigPath: v.KubeconfigPath,
			SupportBundleName: v.SupportBundleName, Ready: v.Ready, StartPhase: v.StartPhase,
			UploadSessionID: v.UploadSessionID,
		}
		if v.StartTime != nil {
			started, err := parseTime(*v.StartTime)
			if err != nil {
				return nil, err
			}
			out.StartTime = &started
		}
		ws.Versions = append(ws.Versions, out)
	}
	return ws, nil
}

// Workspaces stores one user's workspaces and their versions in Workspace
// resources. Authorization is decided by spec.owner, never by labels or names.
type Workspaces struct {
	client    dynamic.Interface
	namespace string
	owner     string
}

func NewWorkspaces(client dynamic.Interface, namespace, owner string) *Workspaces {
	return &Workspaces{client: client, namespace: namespace, owner: owner}
}

func hashHex(parts ...string) string {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			h.Write([]byte{0})
		}
		h.Write([]byte(part))
	}
	return hex.EncodeToString(h.Sum(nil))
}

func ownerHash(owner string) string { return hashHex(owner)[:32] }

func workspaceObjectName(owner, name string) string {
	return "ws-" + hashHex(owner, name)[:40]
}

func (s *Workspaces) resource() dynamic.ResourceInterface {
	return s.client.Resource(WorkspaceGVR).Namespace(s.namespace)
}

func toUnstructured(spec any) (map[string]any, error) {
	raw, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	var content map[string]any
	err = json.Unmarshal(raw, &content)
	return content, err
}

func (s *Workspaces) toObject(ws model.Workspace) (*unstructured.Unstructured, error) {
	content, err := toUnstructured(toSpec(s.owner, ws))
	if err != nil {
		return nil, err
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": content}}
	obj.SetAPIVersion(v1alpha1.GroupName + "/" + v1alpha1.Version)
	obj.SetKind("Workspace")
	obj.SetName(workspaceObjectName(s.owner, ws.Name))
	obj.SetNamespace(s.namespace)
	obj.SetLabels(map[string]string{ownerLabel: ownerHash(s.owner)})
	return obj, nil
}

// fromObject returns os.ErrNotExist for objects that belong to another owner
// or name, so a mislabeled or colliding object is never exposed.
func (s *Workspaces) fromObject(obj *unstructured.Unstructured, name string) (*model.Workspace, error) {
	raw, err := json.Marshal(obj.Object["spec"])
	if err != nil {
		return nil, err
	}
	var spec v1alpha1.WorkspaceSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, fmt.Errorf("decode workspace %q: %w", obj.GetName(), err)
	}
	if spec.Owner != s.owner || (name != "" && spec.Name != name) {
		return nil, os.ErrNotExist
	}
	ws, err := fromSpec(spec)
	if err != nil {
		return nil, fmt.Errorf("decode workspace %q: %w", obj.GetName(), err)
	}
	return ws, nil
}

func mapError(err error, action string) error {
	switch {
	case err == nil:
		return nil
	case apierrors.IsNotFound(err):
		return os.ErrNotExist
	case apierrors.IsAlreadyExists(err):
		return os.ErrExist
	default:
		return fmt.Errorf("%s: %w", action, err)
	}
}

func (s *Workspaces) CreateWorkspace(ws model.Workspace) error {
	obj, err := s.toObject(ws)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	_, err = s.resource().Create(ctx, obj, metav1.CreateOptions{})
	return mapError(err, "create workspace")
}

func (s *Workspaces) ListWorkspaces() ([]model.Workspace, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	list, err := s.resource().List(ctx, metav1.ListOptions{LabelSelector: ownerLabel + "=" + ownerHash(s.owner)})
	if err != nil {
		return nil, fmt.Errorf("list workspaces: %w", err)
	}
	result := make([]model.Workspace, 0, len(list.Items))
	for i := range list.Items {
		ws, err := s.fromObject(&list.Items[i], "")
		if err == os.ErrNotExist {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, *ws)
	}
	return result, nil
}

func (s *Workspaces) GetWorkspace(name string) (*model.Workspace, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	obj, err := s.resource().Get(ctx, workspaceObjectName(s.owner, name), metav1.GetOptions{})
	if err != nil {
		return nil, mapError(err, "get workspace")
	}
	return s.fromObject(obj, name)
}

// MutateWorkspace applies fn with optimistic concurrency. fn may run more than
// once, so it must only depend on the workspace it receives.
func (s *Workspaces) MutateWorkspace(name string, fn func(*model.Workspace) error) error {
	var fnErr error
	err := retry.RetryOnConflict(conflictBackoff, func() error {
		ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
		defer cancel()
		obj, err := s.resource().Get(ctx, workspaceObjectName(s.owner, name), metav1.GetOptions{})
		if err != nil {
			return mapError(err, "get workspace")
		}
		ws, err := s.fromObject(obj, name)
		if err != nil {
			return err
		}
		if fnErr = fn(ws); fnErr != nil {
			return nil
		}
		ws.Name = name
		next, err := s.toObject(*ws)
		if err != nil {
			return err
		}
		obj.Object["spec"] = next.Object["spec"]
		_, err = s.resource().Update(ctx, obj, metav1.UpdateOptions{})
		if apierrors.IsConflict(err) {
			return err
		}
		return mapError(err, "update workspace")
	})
	if fnErr != nil {
		return fnErr
	}
	if apierrors.IsConflict(err) {
		return fmt.Errorf("update workspace %q: too many concurrent changes: %w", name, err)
	}
	return err
}

func (s *Workspaces) DeleteWorkspace(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	objName := workspaceObjectName(s.owner, name)
	obj, err := s.resource().Get(ctx, objName, metav1.GetOptions{})
	if err != nil {
		return mapError(err, "get workspace")
	}
	if _, err := s.fromObject(obj, name); err != nil {
		return err
	}
	uid := obj.GetUID()
	err = s.resource().Delete(ctx, objName, metav1.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid}})
	return mapError(err, "delete workspace")
}

package crdstore

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/dynamic"

	"github.com/Yu-Jack/sim-gui/pkg/apis/simgui/v1alpha1"
	"github.com/Yu-Jack/sim-gui/pkg/server/sharing"
)

const recipientLabel = "sim-gui.io/recipient-hash"

var ShareGVR = v1alpha1.WorkspaceShareResource

// Shares keeps one WorkspaceShare per owner, workspace and recipient. The
// object name is derived from that triple, so creation is the uniqueness check.
type Shares struct {
	client    dynamic.Interface
	namespace string
}

func NewShares(client dynamic.Interface, namespace string) *Shares {
	return &Shares{client: client, namespace: namespace}
}

func (s *Shares) resource() dynamic.ResourceInterface {
	return s.client.Resource(ShareGVR).Namespace(s.namespace)
}

func shareObjectName(owner, workspace, recipient string) string {
	return "share-" + hashHex(owner, workspace, recipient)[:40]
}

func (s *Shares) Add(owner, workspace, recipient string) (sharing.Grant, error) {
	spec := v1alpha1.WorkspaceShareSpec{Owner: owner, Workspace: workspace, Recipient: recipient, CreatedAt: formatTime(time.Now())}
	content, err := toUnstructured(spec)
	if err != nil {
		return sharing.Grant{}, err
	}
	obj := &unstructured.Unstructured{Object: map[string]any{"spec": content}}
	obj.SetAPIVersion(v1alpha1.GroupName + "/" + v1alpha1.Version)
	obj.SetKind("WorkspaceShare")
	obj.SetName(shareObjectName(owner, workspace, recipient))
	obj.SetNamespace(s.namespace)
	obj.SetLabels(map[string]string{ownerLabel: ownerHash(owner), recipientLabel: ownerHash(recipient)})
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	if _, err := s.resource().Create(ctx, obj, metav1.CreateOptions{}); err != nil {
		if apierrors.IsAlreadyExists(err) {
			return sharing.Grant{}, sharing.ErrAlreadyShared
		}
		return sharing.Grant{}, fmt.Errorf("create workspace share: %w", err)
	}
	return grantFromSpec(spec)
}

func grantFromSpec(spec v1alpha1.WorkspaceShareSpec) (sharing.Grant, error) {
	created, err := parseTime(spec.CreatedAt)
	if err != nil {
		return sharing.Grant{}, fmt.Errorf("decode workspace share: %w", err)
	}
	return sharing.Grant{Owner: spec.Owner, Workspace: spec.Workspace, Recipient: spec.Recipient, CreatedAt: created}, nil
}

func decodeShare(obj *unstructured.Unstructured) (v1alpha1.WorkspaceShareSpec, error) {
	var spec v1alpha1.WorkspaceShareSpec
	raw, err := json.Marshal(obj.Object["spec"])
	if err == nil {
		err = json.Unmarshal(raw, &spec)
	}
	if err != nil {
		return v1alpha1.WorkspaceShareSpec{}, fmt.Errorf("decode workspace share %q: %w", obj.GetName(), err)
	}
	return spec, nil
}

func (s *Shares) Revoke(owner, workspace, recipient string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	err := s.resource().Delete(ctx, shareObjectName(owner, workspace, recipient), metav1.DeleteOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("revoke workspace share: %w", err)
	}
	return true, nil
}

func (s *Shares) list(selector string) ([]v1alpha1.WorkspaceShareSpec, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	list, err := s.resource().List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, fmt.Errorf("list workspace shares: %w", err)
	}
	result := make([]v1alpha1.WorkspaceShareSpec, 0, len(list.Items))
	for i := range list.Items {
		spec, err := decodeShare(&list.Items[i])
		if err != nil {
			return nil, err
		}
		result = append(result, spec)
	}
	return result, nil
}

func (s *Shares) RevokeWorkspace(owner, workspace string) error {
	specs, err := s.list(ownerLabel + "=" + ownerHash(owner))
	if err != nil {
		return err
	}
	for _, spec := range specs {
		if spec.Owner != owner || spec.Workspace != workspace {
			continue
		}
		if _, err := s.Revoke(owner, workspace, spec.Recipient); err != nil {
			return err
		}
	}
	return nil
}

func (s *Shares) ListForWorkspace(owner, workspace string) ([]sharing.Grant, error) {
	specs, err := s.list(ownerLabel + "=" + ownerHash(owner))
	if err != nil {
		return nil, err
	}
	result := make([]sharing.Grant, 0)
	for _, spec := range specs {
		if spec.Owner == owner && spec.Workspace == workspace {
			grant, err := grantFromSpec(spec)
			if err != nil {
				return nil, err
			}
			result = append(result, grant)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.Before(result[j].CreatedAt) })
	return result, nil
}

func (s *Shares) ListForRecipient(recipient string) ([]sharing.Grant, error) {
	specs, err := s.list(recipientLabel + "=" + ownerHash(recipient))
	if err != nil {
		return nil, err
	}
	result := make([]sharing.Grant, 0)
	for _, spec := range specs {
		if spec.Recipient == recipient {
			grant, err := grantFromSpec(spec)
			if err != nil {
				return nil, err
			}
			result = append(result, grant)
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].CreatedAt.After(result[j].CreatedAt) })
	return result, nil
}

// HasAccess reads the grant directly from the API server instead of a cache,
// so a revoke is effective on every Pod as soon as it is committed.
func (s *Shares) HasAccess(owner, workspace, recipient string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	defer cancel()
	obj, err := s.resource().Get(ctx, shareObjectName(owner, workspace, recipient), metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("get workspace share: %w", err)
	}
	spec, err := decodeShare(obj)
	if err != nil {
		return false, err
	}
	return spec.Owner == owner && spec.Workspace == workspace && spec.Recipient == recipient, nil
}

var _ sharing.Store = (*Shares)(nil)

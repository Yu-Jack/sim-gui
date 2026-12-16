// Package v1alpha1 defines the sim-gui.io custom resources that store
// workspace metadata. Run `make generate` after changing it to refresh the
// deep-copy code and the CRD manifests in deploy/sim-gui-crd.
//
// +kubebuilder:object:generate=true
// +groupName=sim-gui.io
package v1alpha1

import "k8s.io/apimachinery/pkg/runtime/schema"

const (
	GroupName = "sim-gui.io"
	Version   = "v1alpha1"
)

var (
	WorkspaceResource      = schema.GroupVersionResource{Group: GroupName, Version: Version, Resource: "workspaces"}
	WorkspaceShareResource = schema.GroupVersionResource{Group: GroupName, Version: Version, Resource: "workspaceshares"}
	UploadSessionResource  = schema.GroupVersionResource{Group: GroupName, Version: Version, Resource: "uploadsessions"}
	UserProfileResource    = schema.GroupVersionResource{Group: GroupName, Version: Version, Resource: "userprofiles"}
)

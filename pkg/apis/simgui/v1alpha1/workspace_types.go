package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// Workspace holds one user's workspace and its simulator versions. Bundles
// and extracted data stay on the shared volume.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:metadata:annotations="helm.sh/resource-policy=keep"
type Workspace struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec WorkspaceSpec `json:"spec"`
}

// +kubebuilder:object:root=true
type WorkspaceList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Workspace `json:"items"`
}

type WorkspaceSpec struct {
	// Owner is the user key that may access the workspace; it is the
	// authorization source, not the object's labels or name.
	// +kubebuilder:validation:MinLength=1
	Owner string `json:"owner"`
	// +kubebuilder:validation:MinLength=1
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	// RFC 3339 timestamp with nanosecond precision.
	// +kubebuilder:validation:Format=date-time
	CreatedAt string             `json:"createdAt"`
	Versions  []WorkspaceVersion `json:"versions"`
}

type WorkspaceVersion struct {
	ID string `json:"id"`
	// Name is the user-provided name or file name.
	Name string `json:"name,omitempty"`
	// +kubebuilder:validation:Enum=support-bundle;runtime
	Type string `json:"type"`
	// RFC 3339 timestamp with nanosecond precision.
	// +kubebuilder:validation:Format=date-time
	CreatedAt         string `json:"createdAt"`
	Path              string `json:"path,omitempty"`
	BundlePath        string `json:"bundlePath,omitempty"`
	KubeconfigPath    string `json:"kubeconfigPath,omitempty"`
	SupportBundleName string `json:"supportBundleName,omitempty"`
	Ready             bool   `json:"ready,omitempty"`
	StartPhase        string `json:"startPhase,omitempty"`
	// RFC 3339 timestamp with nanosecond precision.
	// +kubebuilder:validation:Format=date-time
	StartTime       *string `json:"startTime,omitempty"`
	UploadSessionID string  `json:"uploadSessionID,omitempty"`
}

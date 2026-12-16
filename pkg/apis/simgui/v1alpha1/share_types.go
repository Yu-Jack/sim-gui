package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// WorkspaceShare grants one recipient read access to one workspace. Its name
// is derived from the owner, workspace and recipient, which keeps grants unique.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:metadata:annotations="helm.sh/resource-policy=keep"
type WorkspaceShare struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec WorkspaceShareSpec `json:"spec"`
}

// +kubebuilder:object:root=true
type WorkspaceShareList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []WorkspaceShare `json:"items"`
}

type WorkspaceShareSpec struct {
	// +kubebuilder:validation:MinLength=1
	Owner string `json:"owner"`
	// +kubebuilder:validation:MinLength=1
	Workspace string `json:"workspace"`
	// +kubebuilder:validation:MinLength=1
	Recipient string `json:"recipient"`
	// RFC 3339 timestamp with nanosecond precision.
	// +kubebuilder:validation:Format=date-time
	CreatedAt string `json:"createdAt"`
}

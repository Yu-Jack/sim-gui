package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// UserProfile records the public GitHub identity used to label a user. It
// never holds credentials.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:metadata:annotations="helm.sh/resource-policy=keep"
type UserProfile struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec UserProfileSpec `json:"spec"`
}

// +kubebuilder:object:root=true
type UserProfileList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []UserProfile `json:"items"`
}

type UserProfileSpec struct {
	// ID is the immutable numeric GitHub user ID.
	// +kubebuilder:validation:Minimum=1
	ID uint64 `json:"id"`
	// +kubebuilder:validation:MinLength=1
	Login string `json:"login"`
}

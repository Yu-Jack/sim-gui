package v1alpha1

import metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

// UploadSession is the metadata and shared state of a resumable upload. Chunk
// contents stay on the shared volume.
//
// +kubebuilder:object:root=true
// +kubebuilder:resource:scope=Namespaced
// +kubebuilder:metadata:annotations="helm.sh/resource-policy=keep"
type UploadSession struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   UploadSessionSpec   `json:"spec"`
	Status UploadSessionStatus `json:"status,omitempty"`
}

// +kubebuilder:object:root=true
type UploadSessionList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []UploadSession `json:"items"`
}

type UploadSessionSpec struct {
	// +kubebuilder:validation:MinLength=1
	Owner string `json:"owner"`
	// +kubebuilder:validation:MinLength=1
	Workspace string `json:"workspace"`
	// Mode is empty for browser uploads and "mcp" for batch imports.
	Mode       string                      `json:"mode,omitempty"`
	TotalBytes int64                       `json:"totalBytes"`
	ChunkSize  int64                       `json:"chunkSize"`
	Files      []UploadSessionFile         `json:"files"`
	Import     *UploadSessionImportOptions `json:"import,omitempty"`
}

type UploadSessionFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	Group  int    `json:"group,omitempty"`
	Mtime  string `json:"mtime,omitempty"`
}

type UploadSessionImportOptions struct {
	AutoStart bool `json:"autoStart"`
	WaitReady bool `json:"waitReady"`
}

type UploadSessionStatus struct {
	// +kubebuilder:validation:Enum=uploading;processing;complete;failed
	State     string `json:"state,omitempty"`
	Error     string `json:"error,omitempty"`
	VersionID string `json:"versionID,omitempty"`
	// RFC 3339 timestamp with nanosecond precision.
	// +kubebuilder:validation:Format=date-time
	ExpiresAt string `json:"expiresAt,omitempty"`
	// ImportHolder identifies the server process running the import; other
	// processes leave the session alone while its heartbeat is recent.
	ImportHolder string `json:"importHolder,omitempty"`
	// RFC 3339 timestamp with nanosecond precision.
	// +kubebuilder:validation:Format=date-time
	ImportHeartbeatAt string `json:"importHeartbeatAt,omitempty"`
	// Observed values are advisory and do not replace chunk integrity checks.
	ObservedChunks     int64                      `json:"observedChunks,omitempty"`
	ObservedSavedBytes int64                      `json:"observedSavedBytes,omitempty"`
	SavedBytes         int64                      `json:"savedBytes,omitempty"`
	Chunks             map[string]string          `json:"chunks,omitempty"`
	Result             *UploadSessionImportResult `json:"result,omitempty"`
}

type UploadSessionImportResult struct {
	Workspace        string                         `json:"workspace"`
	CreatedWorkspace bool                           `json:"createdWorkspace"`
	Versions         []UploadSessionImportedVersion `json:"versions"`
}

type UploadSessionImportedVersion struct {
	VersionID       string   `json:"versionID"`
	Type            string   `json:"type"`
	BundleName      string   `json:"bundleName"`
	SourceFiles     []string `json:"sourceFiles"`
	Timestamp       string   `json:"timestamp,omitempty"`
	TimestampSource string   `json:"timestampSource,omitempty"`
	Started         bool     `json:"started"`
	Ready           bool     `json:"ready"`
	StartError      string   `json:"startError,omitempty"`
	WaitError       string   `json:"waitError,omitempty"`
}

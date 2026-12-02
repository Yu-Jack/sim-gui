package storage

type StorageSummary struct {
	LonghornNodesTotal int `json:"longhornNodesTotal"`
	LonghornNodesReady int `json:"longhornNodesReady"`
	DisksTotal         int `json:"disksTotal"`
	DisksUnhealthy     int `json:"disksUnhealthy"`
	VolumesTotal       int `json:"volumesTotal"`
	VolumesHealthy     int `json:"volumesHealthy"`
	VolumesDegraded    int `json:"volumesDegraded"`
	VolumesFaulted     int `json:"volumesFaulted"`
	VolumesDetached    int `json:"volumesDetached"`
	ReplicasTotal      int `json:"replicasTotal"`
	ReplicasFailed     int `json:"replicasFailed"`
	PVCsTotal          int `json:"pvcsTotal"`
	PVCsUnbound        int `json:"pvcsUnbound"`
	PVsFailed          int `json:"pvsFailed"`
}

type LonghornDiskInfo struct {
	NodeName         string  `json:"nodeName"`
	DiskName         string  `json:"diskName"`
	Path             string  `json:"path"`
	AllowScheduling  bool    `json:"allowScheduling"`
	Ready            bool    `json:"ready"`
	Schedulable      bool    `json:"schedulable"`
	StorageMaximum   int64   `json:"storageMaximum"`
	StorageAvailable int64   `json:"storageAvailable"`
	StorageScheduled int64   `json:"storageScheduled"`
	UsedPercent      float64 `json:"usedPercent"`
	Message          string  `json:"message,omitempty"`
}

type LonghornNodeInfo struct {
	Name            string             `json:"name"`
	AllowScheduling bool               `json:"allowScheduling"`
	Ready           bool               `json:"ready"`
	Schedulable     bool               `json:"schedulable"`
	ReadyMessage    string             `json:"readyMessage,omitempty"`
	Disks           []LonghornDiskInfo `json:"disks"`
}

type StorageVolumeInfo struct {
	Name               string `json:"name"`
	State              string `json:"state"`
	Robustness         string `json:"robustness"`
	CurrentNodeID      string `json:"currentNodeID,omitempty"`
	NumberOfReplicas   int    `json:"numberOfReplicas"`
	ExpectedSCReplicas int    `json:"expectedSCReplicas,omitempty"`
	RunningReplicas    int    `json:"runningReplicas"`
	FailedReplicas     int    `json:"failedReplicas"`
	Size               string `json:"size,omitempty"`
	PVCNamespace       string `json:"pvcNamespace,omitempty"`
	PVCName            string `json:"pvcName,omitempty"`
	PVName             string `json:"pvName,omitempty"`
	VMNamespace        string `json:"vmNamespace,omitempty"`
	VMName             string `json:"vmName,omitempty"`
}

type FailedReplicaInfo struct {
	Name                string `json:"name"`
	VolumeName          string `json:"volumeName"`
	NodeID              string `json:"nodeID,omitempty"`
	DiskID              string `json:"diskID,omitempty"`
	DesireState         string `json:"desireState,omitempty"`
	CurrentState        string `json:"currentState"`
	InstanceManagerName string `json:"instanceManagerName,omitempty"`
	FailedAt            string `json:"failedAt,omitempty"`
}

type UnboundPVCInfo struct {
	Namespace    string `json:"namespace"`
	Name         string `json:"name"`
	Phase        string `json:"phase"`
	StorageClass string `json:"storageClass,omitempty"`
	VolumeName   string `json:"volumeName,omitempty"`
}

type StorageDiagnosticsData struct {
	Summary        StorageSummary      `json:"summary"`
	Nodes          []LonghornNodeInfo  `json:"nodes"`
	Volumes        []StorageVolumeInfo `json:"volumes"`
	FailedReplicas []FailedReplicaInfo `json:"failedReplicas"`
	UnboundPVCs    []UnboundPVCInfo    `json:"unboundPVCs"`
}

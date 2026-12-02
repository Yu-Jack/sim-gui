package drain

type DrainNodeStatus struct {
	Name           string `json:"name"`
	Ready          bool   `json:"ready"`
	Unschedulable  bool   `json:"unschedulable"`
	DrainRequested bool   `json:"drainRequested"`
	DrainForced    bool   `json:"drainForced"`
	MaintainStatus string `json:"maintainStatus,omitempty"`
	ActivePods     int    `json:"activePods"`
}

type DrainBlockingPod struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	NodeName  string `json:"nodeName"`
	OwnerKind string `json:"ownerKind,omitempty"`
	Phase     string `json:"phase"`
}

type LastReplicaBlocker struct {
	NodeName       string `json:"nodeName"`
	VMNamespace    string `json:"vmNamespace"`
	VMName         string `json:"vmName"`
	PVCName        string `json:"pvcName"`
	LonghornVolume string `json:"longhornVolume"`
	HealthyCount   int    `json:"healthyCount"`
	OnTargetNode   bool   `json:"onTargetNode"`
}

type BlockingPDB struct {
	Namespace          string   `json:"namespace"`
	Name               string   `json:"name"`
	CurrentHealthy     int      `json:"currentHealthy"`
	DesiredHealthy     int      `json:"desiredHealthy"`
	ExpectedPods       int      `json:"expectedPods"`
	DisruptionsAllowed int      `json:"disruptionsAllowed"`
	MatchingNodes      []string `json:"matchingNodes"`
	TargetNodes        []string `json:"targetNodes"`
}

type StuckMigrationInfo struct {
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	VMIName    string `json:"vmiName"`
	Phase      string `json:"phase"`
	SourceNode string `json:"sourceNode,omitempty"`
	TargetNode string `json:"targetNode,omitempty"`
}

type DrainSummary struct {
	NodesDrainingOrCordoned int `json:"nodesDrainingOrCordoned"`
	LastReplicaBlockers     int `json:"lastReplicaBlockers"`
	BlockingPDBs            int `json:"blockingPDBs"`
	StuckMigrations         int `json:"stuckMigrations"`
	UnevictedPods           int `json:"unevictedPods"`
}

type DrainDiagnosticsData struct {
	TargetNode          string               `json:"targetNode,omitempty"`
	KubeVirtCPUModel    string               `json:"kubeVirtCPUModel,omitempty"`
	Summary             DrainSummary         `json:"summary"`
	Nodes               []DrainNodeStatus    `json:"nodes"`
	LastReplicaBlockers []LastReplicaBlocker `json:"lastReplicaBlockers"`
	BlockingPDBs        []BlockingPDB        `json:"blockingPDBs"`
	StuckMigrations     []StuckMigrationInfo `json:"stuckMigrations"`
	UnevictedPods       []DrainBlockingPod   `json:"unevictedPods"`
	LastReplicaCheck    DrainCheckStatus     `json:"lastReplicaCheck"`
	PDBCheck            DrainCheckStatus     `json:"pdbCheck"`
}

type DrainCheckStatus struct {
	Complete bool     `json:"complete"`
	Reasons  []string `json:"reasons"`
}

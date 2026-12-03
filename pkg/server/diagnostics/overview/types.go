package overview

import "time"

const (
	highRestartThreshold = 5
	maxWarningEvents     = 30

	// simEventGracePeriod tolerates real events recorded while the support bundle
	// was still being collected after its bundleCreatedAt timestamp.
	simEventGracePeriod = 15 * time.Minute
)

type OverviewSummary struct {
	NodesTotal         int `json:"nodesTotal"`
	NodesReady         int `json:"nodesReady"`
	NodesNotReady      int `json:"nodesNotReady"`
	NodesUnschedulable int `json:"nodesUnschedulable"`
	PodsTotal          int `json:"podsTotal"`
	PodsUnhealthy      int `json:"podsUnhealthy"`
	VolumesTotal       int `json:"volumesTotal"`
	VolumesHealthy     int `json:"volumesHealthy"`
	VolumesDegraded    int `json:"volumesDegraded"`
	VolumesFaulted     int `json:"volumesFaulted"`
	VolumesDetached    int `json:"volumesDetached"`
	VMsTotal           int `json:"vmsTotal"`
	VMsRunning         int `json:"vmsRunning"`
	VMsStopped         int `json:"vmsStopped"`
	VMsAbnormal        int `json:"vmsAbnormal"`
	// VMsShouldBeRunning counts Stopped VMs whose runStrategy (Always/RerunOnFailure)
	// expects them to run; they are included in VMsAbnormal, not VMsStopped.
	VMsShouldBeRunning int `json:"vmsShouldBeRunning"`
	UpgradesTotal      int `json:"upgradesTotal"`
	WarningEventsTotal int `json:"warningEventsTotal"`
	// SimArtifactEvents counts Warning events newer than the bundle creation time;
	// they were emitted by the simulator itself and are excluded from WarningEventsTotal.
	SimArtifactEvents int `json:"simArtifactEvents"`
}

type NodeOverview struct {
	Name           string   `json:"name"`
	Ready          bool     `json:"ready"`
	Unschedulable  bool     `json:"unschedulable"`
	Roles          []string `json:"roles"`
	KubeletVersion string   `json:"kubeletVersion"`
	OSImage        string   `json:"osImage"`
	KernelVersion  string   `json:"kernelVersion"`
	Pressures      []string `json:"pressures"`
	Taints         []string `json:"taints"`
	ReadyMessage   string   `json:"readyMessage,omitempty"`
}

type UnhealthyPod struct {
	Namespace  string `json:"namespace"`
	Name       string `json:"name"`
	Phase      string `json:"phase"`
	Reason     string `json:"reason"`
	Restarts   int    `json:"restarts"`
	NodeName   string `json:"nodeName"`
	ReadyCount string `json:"readyCount"`
	// LastRestartAt is the most recent container restart (RFC3339), so a high
	// restart count can be dated (during an upgrade vs. months ago).
	LastRestartAt     string `json:"lastRestartAt,omitempty"`
	LastRestartReason string `json:"lastRestartReason,omitempty"`
	// LastRestartAge is relative to the bundle creation time, e.g. "3d4h before bundle".
	LastRestartAge string `json:"lastRestartAge,omitempty"`
}

type UnhealthyVolume struct {
	Name         string `json:"name"`
	State        string `json:"state"`
	Robustness   string `json:"robustness"`
	NodeID       string `json:"nodeID"`
	PVCName      string `json:"pvcName,omitempty"`
	PVCNamespace string `json:"pvcNamespace,omitempty"`
	Size         string `json:"size,omitempty"`
}

type AbnormalVM struct {
	Namespace       string `json:"namespace"`
	Name            string `json:"name"`
	PrintableStatus string `json:"printableStatus"`
	Ready           bool   `json:"ready"`
	Reason          string `json:"reason,omitempty"`
	RunStrategy     string `json:"runStrategy,omitempty"`
	ShouldBeRunning bool   `json:"shouldBeRunning,omitempty"`
	// NotReadySince is the Ready=False lastTransitionTime (when the VM stopped).
	NotReadySince string `json:"notReadySince,omitempty"`
}

type UpgradeOverview struct {
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	State     string `json:"state"`
	Completed bool   `json:"completed"`
	Failed    bool   `json:"failed"`
	Message   string `json:"message,omitempty"`
}

type WarningEventOverview struct {
	Namespace     string `json:"namespace"`
	Reason        string `json:"reason"`
	InvolvedKind  string `json:"involvedKind"`
	InvolvedName  string `json:"involvedName"`
	Message       string `json:"message"`
	Count         int    `json:"count"`
	LastTimestamp string `json:"lastTimestamp"`
}

// CPUModelCompatibility describes which nodes can run a named CPU model used by
// the KubeVirt cluster default or by VMs that set it explicitly.
type CPUModelCompatibility struct {
	Model            string   `json:"model"`
	IsDefault        bool     `json:"isDefault"`
	SupportedNodes   []string `json:"supportedNodes"`
	UnsupportedNodes []string `json:"unsupportedNodes"`
	VMs              int      `json:"vms"`
	VMNames          []string `json:"vmNames"`
}

// UncollectedNamespaceImpact describes a namespace missing from the support
// bundle and the evidence that it mattered.
type UncollectedNamespaceImpact struct {
	Namespace        string   `json:"namespace"`
	PVCs             []string `json:"pvcs"`
	MentionedInIssue bool     `json:"mentionedInIssue,omitempty"`
}

type OverviewData struct {
	HarvesterVersion    string                  `json:"harvesterVersion,omitempty"`
	KubernetesVersion   string                  `json:"kubernetesVersion,omitempty"`
	Summary             OverviewSummary         `json:"summary"`
	Nodes               []NodeOverview          `json:"nodes"`
	UnhealthyPods       []UnhealthyPod          `json:"unhealthyPods"`
	UnhealthyVolumes    []UnhealthyVolume       `json:"unhealthyVolumes"`
	AbnormalVMs         []AbnormalVM            `json:"abnormalVMs"`
	Upgrades            []UpgradeOverview       `json:"upgrades"`
	RecentWarningEvents []WarningEventOverview  `json:"recentWarningEvents"`
	KubeVirtCPUModel    string                  `json:"kubeVirtCPUModel,omitempty"`
	CPUModels           []CPUModelCompatibility `json:"cpuModels"`
	// UncollectedNamespaces lists namespaces missing from the bundle, those with
	// PVCs or mentioned in the issue description first.
	UncollectedNamespaces []UncollectedNamespaceImpact `json:"uncollectedNamespaces"`
}

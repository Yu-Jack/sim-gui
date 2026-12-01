package vm

import "github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"

const maxVMEvents = 30

type VMCondition = common.KubeCondition

type VMSummaryInfo struct {
	Name             string            `json:"name"`
	Namespace        string            `json:"namespace"`
	RunStrategy      string            `json:"runStrategy,omitempty"`
	Running          *bool             `json:"running,omitempty"`
	EvictionStrategy string            `json:"evictionStrategy,omitempty"`
	PrintableStatus  string            `json:"printableStatus"`
	Ready            bool              `json:"ready"`
	CPUCores         int               `json:"cpuCores,omitempty"`
	Memory           string            `json:"memory,omitempty"`
	NodeSelector     map[string]string `json:"nodeSelector,omitempty"`
	Conditions       []VMCondition     `json:"conditions"`
}

type VMIInterfaceInfo struct {
	Name          string `json:"name"`
	InterfaceName string `json:"interfaceName,omitempty"`
	IPAddress     string `json:"ipAddress,omitempty"`
	MAC           string `json:"mac,omitempty"`
}

type VMIMigrationStateInfo struct {
	SourceNode   string `json:"sourceNode,omitempty"`
	TargetNode   string `json:"targetNode,omitempty"`
	Completed    bool   `json:"completed"`
	Failed       bool   `json:"failed"`
	EndTimestamp string `json:"endTimestamp,omitempty"`
}

type VMISummaryInfo struct {
	Exists         bool                   `json:"exists"`
	Phase          string                 `json:"phase,omitempty"`
	NodeName       string                 `json:"nodeName,omitempty"`
	GuestOS        string                 `json:"guestOS,omitempty"`
	Interfaces     []VMIInterfaceInfo     `json:"interfaces"`
	MigrationState *VMIMigrationStateInfo `json:"migrationState,omitempty"`
	Conditions     []VMCondition          `json:"conditions"`
}

type VMPodInfo struct {
	Name              string `json:"name"`
	Phase             string `json:"phase"`
	ReadyCount        string `json:"readyCount"`
	Reason            string `json:"reason,omitempty"`
	Restarts          int    `json:"restarts"`
	NodeName          string `json:"nodeName,omitempty"`
	PodIP             string `json:"podIP,omitempty"`
	CreationTimestamp string `json:"creationTimestamp,omitempty"`
}

type VMMigrationInfo struct {
	Name              string `json:"name"`
	Phase             string `json:"phase"`
	CreationTimestamp string `json:"creationTimestamp,omitempty"`
	SourceNode        string `json:"sourceNode,omitempty"`
	TargetNode        string `json:"targetNode,omitempty"`
	SourcePod         string `json:"sourcePod,omitempty"`
	TargetPod         string `json:"targetPod,omitempty"`
	Completed         bool   `json:"completed"`
	Failed            bool   `json:"failed"`
	FailureReason     string `json:"failureReason,omitempty"`
}

type VMImageInfo struct {
	Namespace    string `json:"namespace,omitempty"`
	Name         string `json:"name,omitempty"`
	DisplayName  string `json:"displayName,omitempty"`
	Backend      string `json:"backend,omitempty"`
	Progress     int    `json:"progress,omitempty"`
	Imported     bool   `json:"imported"`
	BackingImage string `json:"backingImage,omitempty"`
	Size         int64  `json:"size,omitempty"`
	VirtualSize  int64  `json:"virtualSize,omitempty"`
}

type VMVolumeReplicaInfo struct {
	Name                string `json:"name"`
	NodeID              string `json:"nodeID,omitempty"`
	DesireState         string `json:"desireState,omitempty"`
	CurrentState        string `json:"currentState"`
	InstanceManagerName string `json:"instanceManagerName,omitempty"`
	DiskPath            string `json:"diskPath,omitempty"`
	DataDirectoryName   string `json:"dataDirectoryName,omitempty"`
	DataPath            string `json:"dataPath,omitempty"`
	FailedAt            string `json:"failedAt,omitempty"`
}

type VMVolumeChain struct {
	DiskName           string                `json:"diskName"`
	SourceType         string                `json:"sourceType"` // pvc | dataVolume | containerDisk | cloudInit | other
	PVCName            string                `json:"pvcName,omitempty"`
	PVCPhase           string                `json:"pvcPhase,omitempty"`
	StorageClass       string                `json:"storageClass,omitempty"`
	IsThirdPartyCSI    bool                  `json:"isThirdPartyCSI,omitempty"`
	VMImage            *VMImageInfo          `json:"vmImage,omitempty"`
	Capacity           string                `json:"capacity,omitempty"`
	PVName             string                `json:"pvName,omitempty"`
	LonghornVolumeName string                `json:"longhornVolumeName,omitempty"`
	LonghornState      string                `json:"longhornState,omitempty"`
	LonghornRobustness string                `json:"longhornRobustness,omitempty"`
	CurrentNodeID      string                `json:"currentNodeID,omitempty"`
	NumberOfReplicas   int                   `json:"numberOfReplicas,omitempty"`
	AccessMode         string                `json:"accessMode,omitempty"`
	DataEngine         string                `json:"dataEngine,omitempty"`
	DataLocality       string                `json:"dataLocality,omitempty"`
	Migratable         *bool                 `json:"migratable,omitempty"`
	Encrypted          bool                  `json:"encrypted,omitempty"`
	ActualSize         int64                 `json:"actualSize,omitempty"`
	BackingImage       string                `json:"backingImage,omitempty"`
	Frontend           string                `json:"frontend,omitempty"`
	EngineImage        string                `json:"engineImage,omitempty"`
	Replicas           []VMVolumeReplicaInfo `json:"replicas,omitempty"`
}

type VMNetworkInfo struct {
	Name              string `json:"name"`
	Type              string `json:"type"` // pod | multus
	MultusNetworkName string `json:"multusNetworkName,omitempty"`
	NADExists         *bool  `json:"nadExists,omitempty"`
	NADStatus         string `json:"nadStatus,omitempty"` // found | missing | not_collected
	Bridge            string `json:"bridge,omitempty"`
	VlanID            *int   `json:"vlanID,omitempty"`
	MAC               string `json:"mac,omitempty"`
	IPAddress         string `json:"ipAddress,omitempty"`
}

type VMEventInfo struct {
	Type          string `json:"type"`
	Reason        string `json:"reason"`
	InvolvedKind  string `json:"involvedKind"`
	InvolvedName  string `json:"involvedName"`
	Message       string `json:"message"`
	Count         int    `json:"count"`
	LastTimestamp string `json:"lastTimestamp"`
}

type VMInspectorData struct {
	VM             VMSummaryInfo              `json:"vm"`
	VMI            VMISummaryInfo             `json:"vmi"`
	KubeVirtConfig *common.KubeVirtConfigInfo `json:"kubeVirtConfig,omitempty"`
	Pods           []VMPodInfo                `json:"pods"`
	Migrations     []VMMigrationInfo          `json:"migrations"`
	Volumes        []VMVolumeChain            `json:"volumes"`
	Networks       []VMNetworkInfo            `json:"networks"`
	Events         []VMEventInfo              `json:"events"`
}

type VMInventory struct {
	Namespaces      []string            `json:"namespaces"`
	VMsByNamespace  map[string][]string `json:"vmsByNamespace"`
	TotalMigrations int                 `json:"totalMigrations,omitempty"`
}

// ListVMInventory queries all VirtualMachines across all namespaces in a single kubectl call
// and returns only namespaces that contain at least one VM, along with their sorted VM names.

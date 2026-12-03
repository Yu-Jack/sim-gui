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

type VMDeviceSRIOVGPUInfo struct {
	Name      string `json:"name"`
	NodeName  string `json:"nodeName,omitempty"`
	Address   string `json:"address,omitempty"`
	Enabled   bool   `json:"enabled"`
	VFCount   int    `json:"vfCount,omitempty"`
	VGPUCount int    `json:"vgpuCount,omitempty"`
	Missing   bool   `json:"missing,omitempty"`
}

type VMDeviceSRIOVNetworkInfo struct {
	Name          string `json:"name"`
	NodeName      string `json:"nodeName,omitempty"`
	Address       string `json:"address,omitempty"`
	InterfaceName string `json:"interfaceName,omitempty"`
	NumVFs        int    `json:"numVFs"`
	VFCount       int    `json:"vfCount,omitempty"`
	Status        string `json:"status,omitempty"`
	Missing       bool   `json:"missing,omitempty"`
}

type VMDeviceVGPUInfo struct {
	Name                   string `json:"name"`
	NodeName               string `json:"nodeName,omitempty"`
	Address                string `json:"address,omitempty"`
	ParentGPUDeviceAddress string `json:"parentGPUDeviceAddress,omitempty"`
	VGPUTypeName           string `json:"vgpuTypeName,omitempty"`
	ConfiguredVGPUTypeName string `json:"configuredVGPUTypeName,omitempty"`
	Enabled                bool   `json:"enabled"`
	VGPUStatus             string `json:"vgpuStatus,omitempty"`
	UUID                   string `json:"uuid,omitempty"`
	Missing                bool   `json:"missing,omitempty"`
}

type VMDevicePCIInfo struct {
	Name                 string `json:"name"`
	NodeName             string `json:"nodeName,omitempty"`
	Address              string `json:"address,omitempty"`
	VendorID             string `json:"vendorID,omitempty"`
	DeviceID             string `json:"deviceID,omitempty"`
	ClassID              string `json:"classID,omitempty"`
	IOMMUGroup           string `json:"iommuGroup,omitempty"`
	ResourceName         string `json:"resourceName,omitempty"`
	OverrideResourceName string `json:"overrideResourceName,omitempty"`
	KernelDriverInUse    string `json:"kernelDriverInUse,omitempty"`
	Description          string `json:"description,omitempty"`
	Missing              bool   `json:"missing,omitempty"`
}

type VMDevicePCIClaimInfo struct {
	Name                   string   `json:"name"`
	NodeName               string   `json:"nodeName,omitempty"`
	Address                string   `json:"address,omitempty"`
	UserName               string   `json:"userName,omitempty"`
	DisableResourcePooling bool     `json:"disableResourcePooling,omitempty"`
	SkipVFIOBinding        bool     `json:"skipVFIOBinding,omitempty"`
	OverrideResourceName   string   `json:"overrideResourceName,omitempty"`
	KernelDriverToUnbind   string   `json:"kernelDriverToUnbind,omitempty"`
	PassthroughEnabled     bool     `json:"passthroughEnabled"`
	OwnerKinds             []string `json:"ownerKinds,omitempty"`
	Missing                bool     `json:"missing,omitempty"`
}

type VMDeviceUSBInfo struct {
	Name         string `json:"name"`
	NodeName     string `json:"nodeName,omitempty"`
	VendorID     string `json:"vendorID,omitempty"`
	ProductID    string `json:"productID,omitempty"`
	DevicePath   string `json:"devicePath,omitempty"`
	PCIAddress   string `json:"pciAddress,omitempty"`
	ResourceName string `json:"resourceName,omitempty"`
	Description  string `json:"description,omitempty"`
	ClassType    string `json:"classType,omitempty"`
	Enabled      bool   `json:"enabled"`
	Status       string `json:"status,omitempty"`
	Message      string `json:"message,omitempty"`
	Missing      bool   `json:"missing,omitempty"`
}

type VMDeviceUSBClaimInfo struct {
	Name       string `json:"name"`
	UserName   string `json:"userName,omitempty"`
	NodeName   string `json:"nodeName,omitempty"`
	PCIAddress string `json:"pciAddress,omitempty"`
	Missing    bool   `json:"missing,omitempty"`
}

// VMDeviceChainNode represents the resolved hardware -> CRD -> Claim chain for a single device name.
type VMDeviceChainNode struct {
	Name           string                    `json:"name"`
	Kind           string                    `json:"kind"` // sriov-vgpu | sriov-network | pci | usb | legacy-vgpu | unknown
	SRIOVGPU       *VMDeviceSRIOVGPUInfo     `json:"sriovGPU,omitempty"`
	SRIOVNetwork   *VMDeviceSRIOVNetworkInfo `json:"sriovNetwork,omitempty"`
	VGPU           *VMDeviceVGPUInfo         `json:"vgpu,omitempty"`
	PCIDevice      *VMDevicePCIInfo          `json:"pciDevice,omitempty"`
	PCIDeviceClaim *VMDevicePCIClaimInfo     `json:"pciDeviceClaim,omitempty"`
	USBDevice      *VMDeviceUSBInfo          `json:"usbDevice,omitempty"`
	USBDeviceClaim *VMDeviceUSBClaimInfo     `json:"usbDeviceClaim,omitempty"`
}

type VMHostDeviceChain struct {
	SpecType                 string              `json:"specType"` // hostDevice | gpu
	SpecName                 string              `json:"specName"`
	DeviceName               string              `json:"deviceName"`
	PermittedInKubeVirt      *bool               `json:"permittedInKubeVirt,omitempty"`
	PermittedVendorSelector  string              `json:"permittedVendorSelector,omitempty"`
	ExternalResourceProvider bool                `json:"externalResourceProvider,omitempty"`
	SpecChain                *VMDeviceChainNode  `json:"specChain,omitempty"`
	AllocatedDevices         []string            `json:"allocatedDevices,omitempty"`
	AllocatedChains          []VMDeviceChainNode `json:"allocatedChains,omitempty"`
	AllocationMatchesSpec    *bool               `json:"allocationMatchesSpec,omitempty"`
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
	HostDevices    []VMHostDeviceChain        `json:"hostDevices,omitempty"`
	Scheduling     []VMPodScheduling          `json:"scheduling,omitempty"`
	Events         []VMEventInfo              `json:"events"`
}

// VMPodScheduling explains why an unscheduled virt-launcher pod cannot be placed on each node.
type VMPodScheduling struct {
	PodName string                        `json:"podName"`
	Nodes   []common.NodeSchedulingResult `json:"nodes"`
	// BlockingOnAllNodes lists constraints that no node satisfies; empty when nodes fail for different reasons.
	BlockingOnAllNodes []common.SchedulingMismatch `json:"blockingOnAllNodes,omitempty"`
}

type VMInventory struct {
	Namespaces      []string            `json:"namespaces"`
	VMsByNamespace  map[string][]string `json:"vmsByNamespace"`
	TotalMigrations int                 `json:"totalMigrations,omitempty"`
}

// ListVMInventory queries all VirtualMachines across all namespaces in a single kubectl call
// and returns only namespaces that contain at least one VM, along with their sorted VM names.

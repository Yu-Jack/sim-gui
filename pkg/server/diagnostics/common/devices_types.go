package common

// Harvester devices.harvesterhci.io/v1beta1 API shapes
// (mirroring github.com/harvester/pcidevices/pkg/apis/devices.harvesterhci.io/v1beta1).

const (
	DeviceAllocationAnnotationKey        = "harvesterhci.io/deviceAllocationDetails"
	ParentSRIOVGPUDeviceLabel            = "harvesterhci.io/parentSRIOVGPUDevice"
	ParentSRIOVNetworkDeviceLabel        = "harvesterhci.io/parent-sriov-network-device"
	PCIDeviceOverrideResourceNameAnnKey  = "pcidevice.harvesterhci.io/override-resource-name"
	SkipVFIOBindingAnnotationKey         = "pcidevices.harvesterhci.io/skip-vfio-binding"
	SRIOVInterfaceNameAnnotationKey      = "sriov.devices.harvesterhi.io/interface-name" // upstream typo in pcidevices
	SRIOVInterfaceNameAnnotationKeyFixed = "sriov.devices.harvesterhci.io/interface-name"

	VGPUStatusEnabled          = "vGPUConfigured"
	SRIOVNetworkDeviceEnabled  = "sriovNetworkDeviceEnabled"
	USBDeviceStatusOrphaned    = "orphaned"
)

type DeviceAllocationDetails struct {
	GPUs        map[string][]string `json:"gpus,omitempty"`
	HostDevices map[string][]string `json:"hostdevices,omitempty"`
}

type SRIOVGPUDeviceSpec struct {
	Address  string `json:"address"`
	NodeName string `json:"nodeName"`
	Enabled  bool   `json:"enabled"`
}

type SRIOVGPUDeviceStatus struct {
	VFAddresses []string `json:"vfAddresses,omitempty"`
	VGPUDevices []string `json:"vGPUDevices,omitempty"`
}

type SRIOVGPUDeviceResource struct {
	Metadata KubeObjectMeta       `json:"metadata"`
	Spec     SRIOVGPUDeviceSpec   `json:"spec"`
	Status   SRIOVGPUDeviceStatus `json:"status"`
}

type SRIOVNetworkDeviceSpec struct {
	Address  string `json:"address"`
	NodeName string `json:"nodeName"`
	NumVFs   int    `json:"numVFs"`
}

type SRIOVNetworkDeviceStatus struct {
	VFAddresses  []string `json:"vfAddresses,omitempty"`
	VFPCIDevices []string `json:"vfPCIDevices,omitempty"`
	Status       string   `json:"status,omitempty"`
}

type SRIOVNetworkDeviceResource struct {
	Metadata KubeObjectMeta           `json:"metadata"`
	Spec     SRIOVNetworkDeviceSpec   `json:"spec"`
	Status   SRIOVNetworkDeviceStatus `json:"status"`
}

type VGPUDeviceSpec struct {
	VGPUTypeName           string `json:"vGPUTypeName"`
	Address                string `json:"address"`
	Enabled                bool   `json:"enabled"`
	NodeName               string `json:"nodeName"`
	ParentGPUDeviceAddress string `json:"parentGPUDeviceAddress"`
}

type VGPUDeviceStatus struct {
	VGPUStatus             string            `json:"vGPUStatus,omitempty"`
	UUID                   string            `json:"uuid,omitempty"`
	ConfiguredVGPUTypeName string            `json:"configureVGPUTypeName,omitempty"`
	AvailableTypes         map[string]string `json:"availableTypes,omitempty"`
}

type VGPUDeviceResource struct {
	Metadata KubeObjectMeta   `json:"metadata"`
	Spec     VGPUDeviceSpec   `json:"spec"`
	Status   VGPUDeviceStatus `json:"status"`
}

type PCIDeviceStatus struct {
	Address           string `json:"address"`
	VendorID          string `json:"vendorId"`
	DeviceID          string `json:"deviceId"`
	ClassID           string `json:"classId"`
	IOMMUGroup        string `json:"iommuGroup"`
	NodeName          string `json:"nodeName"`
	ResourceName      string `json:"resourceName"`
	Description       string `json:"description"`
	KernelDriverInUse string `json:"kernelDriverInUse,omitempty"`
}

type PCIDeviceResource struct {
	Metadata KubeObjectMeta  `json:"metadata"`
	Status   PCIDeviceStatus `json:"status"`
}

type PCIDeviceClaimSpec struct {
	Address                string `json:"address"`
	NodeName               string `json:"nodeName"`
	UserName               string `json:"userName"`
	DisableResourcePooling bool   `json:"disableResourcePooling,omitempty"`
}

type PCIDeviceClaimStatus struct {
	KernelDriverToUnbind string `json:"kernelDriverToUnbind,omitempty"`
	PassthroughEnabled   bool   `json:"passthroughEnabled"`
}

type PCIDeviceClaimResource struct {
	Metadata KubeObjectMeta       `json:"metadata"`
	Spec     PCIDeviceClaimSpec   `json:"spec"`
	Status   PCIDeviceClaimStatus `json:"status"`
}

type USBDeviceStatus struct {
	VendorID     string `json:"vendorID"`
	ProductID    string `json:"productID"`
	NodeName     string `json:"nodeName"`
	ResourceName string `json:"resourceName"`
	DevicePath   string `json:"devicePath"`
	Description  string `json:"description"`
	PCIAddress   string `json:"pciAddress"`
	ClassType    string `json:"classType,omitempty"`
	Enabled      bool   `json:"enabled"`
	Status       string `json:"status,omitempty"`
	Message      string `json:"message,omitempty"`
}

type USBDeviceResource struct {
	Metadata KubeObjectMeta  `json:"metadata"`
	Status   USBDeviceStatus `json:"status"`
}

type USBDeviceClaimSpec struct {
	UserName string `json:"userName"`
}

type USBDeviceClaimStatus struct {
	NodeName   string `json:"nodeName"`
	PCIAddress string `json:"pciAddress"`
}

type USBDeviceClaimResource struct {
	Metadata KubeObjectMeta       `json:"metadata"`
	Spec     USBDeviceClaimSpec   `json:"spec"`
	Status   USBDeviceClaimStatus `json:"status"`
}

package common

import "encoding/json"

// KubeVirt API shapes (mirroring kubevirt.io/api/core/v1) shared across diagnostic modules.

type KubeVirtPCIHostDevice struct {
	ResourceName             string `json:"resourceName"`
	PCIVendorSelector        string `json:"pciVendorSelector,omitempty"`
	ExternalResourceProvider bool   `json:"externalResourceProvider,omitempty"`
}

type KubeVirtMediatedHostDevice struct {
	ResourceName             string `json:"resourceName"`
	MDEVNameSelector         string `json:"mdevNameSelector,omitempty"`
	ExternalResourceProvider bool   `json:"externalResourceProvider,omitempty"`
}

type KubeVirtUSBHostDevice struct {
	ResourceName             string `json:"resourceName"`
	ExternalResourceProvider bool   `json:"externalResourceProvider,omitempty"`
}

type KubeVirtPermittedHostDevices struct {
	PciHostDevices  []KubeVirtPCIHostDevice      `json:"pciHostDevices,omitempty"`
	MediatedDevices []KubeVirtMediatedHostDevice `json:"mediatedDevices,omitempty"`
	USB             []KubeVirtUSBHostDevice      `json:"usb,omitempty"`
}

type KubeVirtMigrationConfig struct {
	AllowAutoConverge *bool `json:"allowAutoConverge,omitempty"`
	AllowPostCopy     *bool `json:"allowPostCopy,omitempty"`
}

type KubeVirtConfiguration struct {
	CPUModel             string                        `json:"cpuModel,omitempty"`
	Migrations           KubeVirtMigrationConfig       `json:"migrations,omitempty"`
	PermittedHostDevices *KubeVirtPermittedHostDevices `json:"permittedHostDevices,omitempty"`
}

type KubeVirtSpec struct {
	Configuration KubeVirtConfiguration `json:"configuration,omitempty"`
}

type KubeVirtResource struct {
	Metadata KubeObjectMeta `json:"metadata"`
	Spec     KubeVirtSpec   `json:"spec"`
}

// ParseKubeVirtConfig parses KubeVirt CR JSON into KubeVirtConfigInfo.
func ParseKubeVirtConfig(raw string) *KubeVirtConfigInfo {
	var kv KubeVirtResource
	if err := json.Unmarshal([]byte(raw), &kv); err != nil {
		return nil
	}
	return &KubeVirtConfigInfo{
		CPUModel:          kv.Spec.Configuration.CPUModel,
		AllowAutoConverge: kv.Spec.Configuration.Migrations.AllowAutoConverge,
		AllowPostCopy:     kv.Spec.Configuration.Migrations.AllowPostCopy,
	}
}

type RawVMVolumeSpec struct {
	Name                  string `json:"name"`
	PersistentVolumeClaim *struct {
		ClaimName string `json:"claimName"`
	} `json:"persistentVolumeClaim,omitempty"`
	DataVolume *struct {
		Name string `json:"name"`
	} `json:"dataVolume,omitempty"`
	ContainerDisk        any `json:"containerDisk,omitempty"`
	CloudInitNoCloud     any `json:"cloudInitNoCloud,omitempty"`
	CloudInitConfigDrive any `json:"cloudInitConfigDrive,omitempty"`
}

type RawVMNetworkSpec struct {
	Name   string `json:"name"`
	Pod    any    `json:"pod,omitempty"`
	Multus *struct {
		NetworkName string `json:"networkName"`
	} `json:"multus,omitempty"`
}

type RawVMDeviceSpec struct {
	Name       string `json:"name"`
	DeviceName string `json:"deviceName"`
}

type RawVMDomainCPU struct {
	Model   string `json:"model,omitempty"`
	Cores   int    `json:"cores,omitempty"`
	Sockets int    `json:"sockets,omitempty"`
	Threads int    `json:"threads,omitempty"`
}

type RawVMDomainDevices struct {
	HostDevices []RawVMDeviceSpec `json:"hostDevices,omitempty"`
	GPUs        []RawVMDeviceSpec `json:"gpus,omitempty"`
}

type RawVMDomainMemory struct {
	Guest string `json:"guest,omitempty"`
}

type RawVMDomainResources struct {
	Limits struct {
		Memory string `json:"memory,omitempty"`
	} `json:"limits,omitempty"`
	Requests struct {
		Memory string `json:"memory,omitempty"`
	} `json:"requests,omitempty"`
}

type RawVMDomainSpec struct {
	CPU       RawVMDomainCPU       `json:"cpu,omitempty"`
	Devices   RawVMDomainDevices   `json:"devices,omitempty"`
	Memory    RawVMDomainMemory    `json:"memory,omitempty"`
	Resources RawVMDomainResources `json:"resources,omitempty"`
}

type RawVMTemplateSpec struct {
	EvictionStrategy string             `json:"evictionStrategy,omitempty"`
	NodeSelector     map[string]string  `json:"nodeSelector,omitempty"`
	Domain           RawVMDomainSpec    `json:"domain,omitempty"`
	Volumes          []RawVMVolumeSpec  `json:"volumes,omitempty"`
	Networks         []RawVMNetworkSpec `json:"networks,omitempty"`
}

type VirtualMachineResource struct {
	Metadata KubeObjectMeta `json:"metadata"`
	Spec     struct {
		RunStrategy string `json:"runStrategy,omitempty"`
		Running     *bool  `json:"running,omitempty"`
		Template    struct {
			Spec RawVMTemplateSpec `json:"spec"`
		} `json:"template"`
	} `json:"spec"`
	Status struct {
		PrintableStatus string          `json:"printableStatus,omitempty"`
		Ready           bool            `json:"ready"`
		Conditions      []KubeCondition `json:"conditions,omitempty"`
	} `json:"status"`
}

type VMIInterfaceResource struct {
	Name          string `json:"name"`
	InterfaceName string `json:"interfaceName,omitempty"`
	IPAddress     string `json:"ipAddress,omitempty"`
	MAC           string `json:"mac,omitempty"`
}

type VMIMigrationStateResource struct {
	SourceNode   string `json:"sourceNode,omitempty"`
	TargetNode   string `json:"targetNode,omitempty"`
	Completed    bool   `json:"completed"`
	Failed       bool   `json:"failed"`
	EndTimestamp string `json:"endTimestamp,omitempty"`
}

type VirtualMachineInstanceResource struct {
	Metadata KubeObjectMeta `json:"metadata"`
	Status   struct {
		Phase       string `json:"phase,omitempty"`
		NodeName    string `json:"nodeName,omitempty"`
		GuestOSInfo struct {
			PrettyName string `json:"prettyName,omitempty"`
			Name       string `json:"name,omitempty"`
		} `json:"guestOSInfo,omitempty"`
		Interfaces     []VMIInterfaceResource     `json:"interfaces,omitempty"`
		MigrationState *VMIMigrationStateResource `json:"migrationState,omitempty"`
		Conditions     []KubeCondition            `json:"conditions,omitempty"`
	} `json:"status"`
}

package diagnostics

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Yu-Jack/sim-gui/pkg/executor"
	"github.com/Yu-Jack/sim-gui/pkg/server/model"
	"github.com/Yu-Jack/sim-gui/pkg/server/utils"
)

const maxVMEvents = 30

type VMCondition = KubeCondition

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

type KubeVirtConfigInfo struct {
	CPUModel          string `json:"cpuModel,omitempty"`
	AllowAutoConverge *bool  `json:"allowAutoConverge,omitempty"`
	AllowPostCopy     *bool  `json:"allowPostCopy,omitempty"`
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
	VM             VMSummaryInfo       `json:"vm"`
	VMI            VMISummaryInfo      `json:"vmi"`
	KubeVirtConfig *KubeVirtConfigInfo `json:"kubeVirtConfig,omitempty"`
	Pods           []VMPodInfo         `json:"pods"`
	Migrations     []VMMigrationInfo   `json:"migrations"`
	Volumes        []VMVolumeChain     `json:"volumes"`
	Networks       []VMNetworkInfo     `json:"networks"`
	Events         []VMEventInfo       `json:"events"`
}

type VMInventory struct {
	Namespaces      []string            `json:"namespaces"`
	VMsByNamespace  map[string][]string `json:"vmsByNamespace"`
	TotalMigrations int                 `json:"totalMigrations,omitempty"`
}

// ListVMInventory queries all VirtualMachines across all namespaces in a single kubectl call
// and returns only namespaces that contain at least one VM, along with their sorted VM names.
func ListVMInventory(exec executor.Executor) (*VMInventory, error) {
	stdout, stderr, err := utils.ExecKubectl(exec, "get", "virtualmachines.kubevirt.io", "-A", "-o", "json")
	if err != nil && strings.TrimSpace(stdout) == "" {
		if isMissingResourceErr(stderr, err) {
			return &VMInventory{
				Namespaces:     []string{},
				VMsByNamespace: map[string][]string{},
			}, nil
		}
		return nil, fmt.Errorf("failed to list VirtualMachines: %s", formatKubectlErr(err, stderr))
	}

	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &list); err != nil {
		return nil, fmt.Errorf("failed to parse VirtualMachine list: %w", err)
	}

	vmsByNS := map[string][]string{}
	for _, item := range list.Items {
		if item.Metadata.Namespace == "" || item.Metadata.Name == "" {
			continue
		}
		vmsByNS[item.Metadata.Namespace] = append(vmsByNS[item.Metadata.Namespace], item.Metadata.Name)
	}

	namespaces := make([]string, 0, len(vmsByNS))
	for ns := range vmsByNS {
		sort.Strings(vmsByNS[ns])
		namespaces = append(namespaces, ns)
	}
	sort.Strings(namespaces)

	return &VMInventory{
		Namespaces:     namespaces,
		VMsByNamespace: vmsByNS,
	}, nil
}

// ListMigrationVMInventory queries all VirtualMachineInstanceMigrations across all namespaces
// and returns only namespaces and VM names that have at least one migration record.
func ListMigrationVMInventory(exec executor.Executor) (*VMInventory, error) {
	stdout, stderr, err := utils.ExecKubectl(exec, "get", "virtualmachineinstancemigrations.kubevirt.io", "-A", "-o", "json")
	if err != nil && strings.TrimSpace(stdout) == "" {
		if isMissingResourceErr(stderr, err) {
			return &VMInventory{
				Namespaces:     []string{},
				VMsByNamespace: map[string][]string{},
			}, nil
		}
		return nil, fmt.Errorf("failed to list VirtualMachineInstanceMigrations: %s", formatKubectlErr(err, stderr))
	}

	var list struct {
		Items []struct {
			Metadata struct {
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				VMIName string `json:"vmiName"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(stdout), &list); err != nil {
		return nil, fmt.Errorf("failed to parse VirtualMachineInstanceMigration list: %w", err)
	}

	seen := map[string]map[string]struct{}{}
	for _, item := range list.Items {
		ns := item.Metadata.Namespace
		vm := item.Spec.VMIName
		if ns == "" || vm == "" {
			continue
		}
		if seen[ns] == nil {
			seen[ns] = map[string]struct{}{}
		}
		seen[ns][vm] = struct{}{}
	}

	namespaces := make([]string, 0, len(seen))
	vmsByNS := make(map[string][]string, len(seen))
	for ns, vmSet := range seen {
		namespaces = append(namespaces, ns)
		vms := make([]string, 0, len(vmSet))
		for vm := range vmSet {
			vms = append(vms, vm)
		}
		sort.Strings(vms)
		vmsByNS[ns] = vms
	}
	sort.Strings(namespaces)

	return &VMInventory{
		Namespaces:      namespaces,
		VMsByNamespace:  vmsByNS,
		TotalMigrations: len(list.Items),
	}, nil
}

// RunVMInspector inspects a single VirtualMachine end-to-end across VM, VMI,
// virt-launcher pods, migrations, PVC -> PV -> Longhorn Volume chain, NAD networks, and events.
func RunVMInspector(exec executor.Executor, version model.Version, workspaceName, namespace, vmName string) (*DiagnosticReport, error) {
	if err := utils.ValidateK8sName("namespace", namespace); err != nil {
		return nil, err
	}
	if err := utils.ValidateK8sName("vmName", vmName); err != nil {
		return nil, err
	}

	report := newReport("vm", workspaceName, version)

	data := &VMInspectorData{
		VM:         VMSummaryInfo{Name: vmName, Namespace: namespace, Conditions: []VMCondition{}},
		VMI:        VMISummaryInfo{Interfaces: []VMIInterfaceInfo{}, Conditions: []VMCondition{}},
		Pods:       []VMPodInfo{},
		Migrations: []VMMigrationInfo{},
		Volumes:    []VMVolumeChain{},
		Networks:   []VMNetworkInfo{},
		Events:     []VMEventInfo{},
	}

	var (
		vmRes         kubectlResult
		vmiRes        kubectlResult
		kvConfigRes   kubectlResult
		podsHarvRes   kubectlResult
		podsKVRes     kubectlResult
		migrationsRes kubectlResult
		pvcsRes       kubectlResult
		scsRes        kubectlResult
		vmImagesRes   kubectlResult
		lhVolsRes     kubectlResult
		lhReplicasRes kubectlResult
		nadsRes       kubectlResult
		eventsRes     kubectlResult
	)

	batch := newKubectlBatch(exec)
	batch.Run(&vmRes, "get", "virtualmachine.kubevirt.io", vmName, "-n", namespace, "-o", "json")
	batch.Run(&vmiRes, "get", "virtualmachineinstance.kubevirt.io", vmName, "-n", namespace, "-o", "json")
	batch.Run(&kvConfigRes, "get", "kubevirt.kubevirt.io", "kubevirt", "-n", "harvester-system", "-o", "json")
	batch.Run(&podsHarvRes, "get", "pods", "-n", namespace, "-l", fmt.Sprintf("harvesterhci.io/vmName=%s", vmName), "-o", "json")
	batch.Run(&podsKVRes, "get", "pods", "-n", namespace, "-l", fmt.Sprintf("vm.kubevirt.io/name=%s", vmName), "-o", "json")
	batch.Run(&migrationsRes, "get", "virtualmachineinstancemigrations.kubevirt.io", "-n", namespace, "-o", "json")
	batch.Run(&pvcsRes, "get", "pvc", "-n", namespace, "-o", "json")
	batch.Run(&scsRes, "get", "storageclass", "-o", "json")
	batch.Run(&vmImagesRes, "get", "virtualmachineimages.harvesterhci.io", "-A", "-o", "json")
	batch.Run(&lhVolsRes, "get", "volumes.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&lhReplicasRes, "get", "replicas.longhorn.io", "-n", "longhorn-system", "-o", "json")
	batch.Run(&nadsRes, "get", "network-attachment-definitions.k8s.cni.cncf.io", "-A", "-o", "json")
	batch.Run(&eventsRes, "get", "events", "-n", namespace, "-o", "json")
	batch.Wait()

	if vmRes.err != nil || strings.TrimSpace(vmRes.stdout) == "" {
		return nil, fmt.Errorf("VirtualMachine %s/%s not found: %s", namespace, vmName, formatKubectlErr(vmRes.err, vmRes.stderr))
	}

	// 1. Parse VM spec & status (also extracts volume specs & network specs)
	volSpecs, netSpecs, err := parseVMResource(vmRes.stdout, data, report)
	if err != nil {
		return nil, fmt.Errorf("failed to parse VirtualMachine %s/%s: %w", namespace, vmName, err)
	}

	// 1b. Parse KubeVirt cluster config (optional)
	if kvConfigRes.err == nil && strings.TrimSpace(kvConfigRes.stdout) != "" {
		data.KubeVirtConfig = parseKubeVirtConfig(kvConfigRes.stdout)
	}

	// 2. Parse VMI (optional — absent when VM is stopped)
	if vmiRes.err == nil && strings.TrimSpace(vmiRes.stdout) != "" {
		if err := parseVMIResource(vmiRes.stdout, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("vmi: %v", err))
		}
	} else {
		// Check if VM expects to be running while VMI does not exist
		expectedRunning := isVMExpectedRunning(data.VM)
		if expectedRunning && !strings.EqualFold(data.VM.PrintableStatus, "Stopped") && !strings.EqualFold(data.VM.PrintableStatus, "Halted") {
			report.Findings = append(report.Findings, Finding{
				Severity:   SeverityCritical,
				Category:   "vm",
				Resource:   fmt.Sprintf("vm/%s/%s", namespace, vmName),
				Title:      "VirtualMachineInstance is missing for a non-stopped VM",
				Message:    fmt.Sprintf("VM printableStatus is %q, but no VirtualMachineInstance exists.", data.VM.PrintableStatus),
				Suggestion: "Check VM conditions and namespace events below for scheduling, volume, or virt-controller errors.",
			})
		}
	}

	// 3. Parse virt-launcher Pods (merge harvesterhci.io/vmName and vm.kubevirt.io/name selectors)
	podNames := map[string]struct{}{}
	if err := parseVMPods(podsHarvRes.stdout, podsKVRes.stdout, data, report, podNames); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("pods: %v", err))
	}

	// 4. Parse Migrations
	migrationNames := map[string]struct{}{}
	if migrationsRes.err != nil && strings.TrimSpace(migrationsRes.stdout) == "" {
		if !isMissingResourceErr(migrationsRes.stderr, migrationsRes.err) {
			report.Warnings = append(report.Warnings, fmt.Sprintf("migrations: %s", formatKubectlErr(migrationsRes.err, migrationsRes.stderr)))
		}
	} else if err := parseVMMigrations(migrationsRes.stdout, vmName, data, report, migrationNames); err != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("migrations: %v", err))
	}

	// 5. Link Storage Chain: VM volumes -> PVC -> SC/VMImage -> PV -> Longhorn Volume -> Replicas
	pvcNames := map[string]struct{}{}
	linkVMStorage(volSpecs, namespace, pvcsRes.stdout, scsRes.stdout, vmImagesRes.stdout, lhVolsRes.stdout, lhReplicasRes.stdout, data, report, pvcNames)

	// 6. Link Networks: VM networks -> NAD + VMI interfaces
	linkVMNetworks(netSpecs, namespace, nadsRes.stdout, data, report)

	// 7. Filter relevant Events
	if eventsRes.err == nil && strings.TrimSpace(eventsRes.stdout) != "" {
		if err := parseVMEvents(eventsRes.stdout, vmName, podNames, pvcNames, migrationNames, data, report); err != nil {
			report.Warnings = append(report.Warnings, fmt.Sprintf("events: %v", err))
		}
	}

	finalizeReport(report, data, buildVMSummaryText(data, countFindings(report.Findings)))
	return report, nil
}

type rawVMVolumeSpec struct {
	Name                  string
	PersistentVolumeClaim *struct {
		ClaimName string `json:"claimName"`
	} `json:"persistentVolumeClaim"`
	DataVolume *struct {
		Name string `json:"name"`
	} `json:"dataVolume"`
	ContainerDisk   any `json:"containerDisk"`
	CloudInitNoCloud any `json:"cloudInitNoCloud"`
	CloudInitConfigDrive any `json:"cloudInitConfigDrive"`
}

type rawVMNetworkSpec struct {
	Name   string `json:"name"`
	Pod    any    `json:"pod"`
	Multus *struct {
		NetworkName string `json:"networkName"`
	} `json:"multus"`
}

func parseVMResource(raw string, data *VMInspectorData, report *DiagnosticReport) ([]rawVMVolumeSpec, []rawVMNetworkSpec, error) {
	var vm struct {
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Spec struct {
			RunStrategy string `json:"runStrategy"`
			Running     *bool  `json:"running"`
			Template    struct {
				Spec struct {
					EvictionStrategy string            `json:"evictionStrategy"`
					NodeSelector     map[string]string `json:"nodeSelector"`
					Domain       struct {
						CPU struct {
							Cores   int `json:"cores"`
							Sockets int `json:"sockets"`
							Threads int `json:"threads"`
						} `json:"cpu"`
						Memory struct {
							Guest string `json:"guest"`
						} `json:"memory"`
						Resources struct {
							Limits struct {
								Memory string `json:"memory"`
							} `json:"limits"`
							Requests struct {
								Memory string `json:"memory"`
							} `json:"requests"`
						} `json:"resources"`
					} `json:"domain"`
					Volumes  []rawVMVolumeSpec  `json:"volumes"`
					Networks []rawVMNetworkSpec `json:"networks"`
				} `json:"spec"`
			} `json:"template"`
		} `json:"spec"`
		Status struct {
			PrintableStatus string        `json:"printableStatus"`
			Ready           bool          `json:"ready"`
			Conditions      []VMCondition `json:"conditions"`
		} `json:"status"`
	}

	if err := json.Unmarshal([]byte(raw), &vm); err != nil {
		return nil, nil, err
	}

	cores := vm.Spec.Template.Spec.Domain.CPU.Cores
	if vm.Spec.Template.Spec.Domain.CPU.Sockets > 1 && cores > 0 {
		cores *= vm.Spec.Template.Spec.Domain.CPU.Sockets
	}
	mem := vm.Spec.Template.Spec.Domain.Memory.Guest
	if mem == "" {
		mem = vm.Spec.Template.Spec.Domain.Resources.Limits.Memory
	}
	if mem == "" {
		mem = vm.Spec.Template.Spec.Domain.Resources.Requests.Memory
	}

	data.VM = VMSummaryInfo{
		Name:             vm.Metadata.Name,
		Namespace:        vm.Metadata.Namespace,
		RunStrategy:      vm.Spec.RunStrategy,
		Running:          vm.Spec.Running,
		EvictionStrategy: vm.Spec.Template.Spec.EvictionStrategy,
		PrintableStatus:  defaultString(vm.Status.PrintableStatus, "Unknown"),
		Ready:            vm.Status.Ready,
		CPUCores:         cores,
		Memory:           mem,
		NodeSelector:     vm.Spec.Template.Spec.NodeSelector,
		Conditions:       vm.Status.Conditions,
	}
	if data.VM.Conditions == nil {
		data.VM.Conditions = []VMCondition{}
	}

	ps := data.VM.PrintableStatus
	if ps != "Running" && ps != "Stopped" && ps != "Halted" {
		sev := SeverityWarning
		if strings.Contains(strings.ToLower(ps), "error") || strings.Contains(strings.ToLower(ps), "crash") {
			sev = SeverityCritical
		}
		report.Findings = append(report.Findings, Finding{
			Severity:   sev,
			Category:   "vm",
			Resource:   fmt.Sprintf("vm/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      fmt.Sprintf("VM is in %s state", ps),
			Message:    defaultString(findVMConditionMessage(data.VM.Conditions), fmt.Sprintf("VirtualMachine printableStatus is %s (ready=%v)", ps, data.VM.Ready)),
			Suggestion: "Inspect VM conditions, virt-launcher pod status, and storage volumes below.",
		})
	} else if ps == "Running" && !data.VM.Ready {
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityWarning,
			Category:   "vm",
			Resource:   fmt.Sprintf("vm/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      "VM reports Running but Ready=False",
			Message:    defaultString(findVMConditionMessage(data.VM.Conditions), "VM Ready condition is False"),
			Suggestion: "Check VMI conditions and virt-launcher pod readiness.",
		})
	}

	return vm.Spec.Template.Spec.Volumes, vm.Spec.Template.Spec.Networks, nil
}

func isVMExpectedRunning(vm VMSummaryInfo) bool {
	if vm.Running != nil {
		return *vm.Running
	}
	switch strings.ToLower(vm.RunStrategy) {
	case "halted", "manual":
		return false
	default:
		return true
	}
}

func findVMConditionMessage(conds []VMCondition) string {
	for _, c := range conds {
		if c.Status == "False" && (c.Message != "" || c.Reason != "") {
			return fmt.Sprintf("%s: %s", c.Type, defaultString(c.Message, c.Reason))
		}
	}
	return ""
}

func parseVMIResource(raw string, data *VMInspectorData, report *DiagnosticReport) error {
	var vmi struct {
		Status struct {
			Phase          string `json:"phase"`
			NodeName       string `json:"nodeName"`
			GuestOSInfo    struct {
				PrettyName string `json:"prettyName"`
				Name       string `json:"name"`
			} `json:"guestOSInfo"`
			Interfaces     []VMIInterfaceInfo     `json:"interfaces"`
			MigrationState *VMIMigrationStateInfo `json:"migrationState"`
			Conditions     []VMCondition          `json:"conditions"`
		} `json:"status"`
	}

	if err := json.Unmarshal([]byte(raw), &vmi); err != nil {
		return err
	}

	guestOS := vmi.Status.GuestOSInfo.PrettyName
	if guestOS == "" {
		guestOS = vmi.Status.GuestOSInfo.Name
	}

	data.VMI = VMISummaryInfo{
		Exists:         true,
		Phase:          vmi.Status.Phase,
		NodeName:       vmi.Status.NodeName,
		GuestOS:        guestOS,
		Interfaces:     vmi.Status.Interfaces,
		MigrationState: vmi.Status.MigrationState,
		Conditions:     vmi.Status.Conditions,
	}
	if data.VMI.Interfaces == nil {
		data.VMI.Interfaces = []VMIInterfaceInfo{}
	}
	if data.VMI.Conditions == nil {
		data.VMI.Conditions = []VMCondition{}
	}

	if vmi.Status.Phase != "" && vmi.Status.Phase != "Running" {
		sev := SeverityWarning
		if vmi.Status.Phase == "Failed" {
			sev = SeverityCritical
		}
		report.Findings = append(report.Findings, Finding{
			Severity:   sev,
			Category:   "vmi",
			Resource:   fmt.Sprintf("vmi/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      fmt.Sprintf("VMI phase is %s", vmi.Status.Phase),
			Message:    defaultString(findVMConditionMessage(data.VMI.Conditions), fmt.Sprintf("VMI on node %q is in phase %s", vmi.Status.NodeName, vmi.Status.Phase)),
			Suggestion: fmt.Sprintf("Check virt-handler and virt-launcher logs on node %s.", defaultString(vmi.Status.NodeName, "<unscheduled>")),
		})
	}

	if vmi.Status.MigrationState != nil && vmi.Status.MigrationState.Failed {
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityWarning,
			Category:   "migration",
			Resource:   fmt.Sprintf("vmi/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      "Latest VMI live migration failed",
			Message:    fmt.Sprintf("Migration from %s to %s failed.", vmi.Status.MigrationState.SourceNode, vmi.Status.MigrationState.TargetNode),
			Suggestion: "Switch to the Live Migration tab to check nodeSelector/node label compatibility, or inspect VMIM details below.",
		})
	}

	return nil
}

func parseVMPods(harvRaw, kvRaw string, data *VMInspectorData, report *DiagnosticReport, podNames map[string]struct{}) error {
	type podList struct {
		Items []struct {
			Metadata struct {
				Name              string `json:"name"`
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			Spec struct {
				NodeName string `json:"nodeName"`
			} `json:"spec"`
			Status struct {
				Phase             string `json:"phase"`
				Reason            string `json:"reason"`
				PodIP             string `json:"podIP"`
				ContainerStatuses []struct {
					Ready        bool `json:"ready"`
					RestartCount int  `json:"restartCount"`
					State        struct {
						Waiting *struct {
							Reason string `json:"reason"`
						} `json:"waiting"`
						Terminated *struct {
							Reason   string `json:"reason"`
							ExitCode int    `json:"exitCode"`
						} `json:"terminated"`
					} `json:"state"`
				} `json:"containerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}

	for _, raw := range []string{harvRaw, kvRaw} {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var list podList
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			continue
		}
		for _, item := range list.Items {
			if _, seen := podNames[item.Metadata.Name]; seen {
				continue
			}
			podNames[item.Metadata.Name] = struct{}{}

			total := len(item.Status.ContainerStatuses)
			ready := 0
			restarts := 0
			reason := item.Status.Reason
			isCritical := false
			for _, cs := range item.Status.ContainerStatuses {
				if cs.Ready {
					ready++
				}
				restarts += cs.RestartCount
				if cs.State.Waiting != nil && cs.State.Waiting.Reason != "" {
					if reason == "" {
						reason = cs.State.Waiting.Reason
					}
					if isCriticalPodReason(cs.State.Waiting.Reason) {
						isCritical = true
					}
				}
				if cs.State.Terminated != nil && cs.State.Terminated.ExitCode != 0 {
					if reason == "" {
						reason = defaultString(cs.State.Terminated.Reason, fmt.Sprintf("ExitCode:%d", cs.State.Terminated.ExitCode))
					}
					isCritical = true
				}
			}

			p := VMPodInfo{
				Name:              item.Metadata.Name,
				Phase:             item.Status.Phase,
				ReadyCount:        fmt.Sprintf("%d/%d", ready, total),
				Reason:            reason,
				Restarts:          restarts,
				NodeName:          item.Spec.NodeName,
				PodIP:             item.Status.PodIP,
				CreationTimestamp: item.Metadata.CreationTimestamp,
			}
			data.Pods = append(data.Pods, p)

			if p.Phase == "Failed" || p.Phase == "Pending" || isCritical || (p.Phase == "Running" && total > 0 && ready < total) {
				sev := SeverityWarning
				if p.Phase == "Failed" || isCritical {
					sev = SeverityCritical
				}
				report.Findings = append(report.Findings, Finding{
					Severity:   sev,
					Category:   "pod",
					Resource:   fmt.Sprintf("pod/%s/%s", data.VM.Namespace, p.Name),
					Title:      fmt.Sprintf("virt-launcher pod is %s (%s)", p.Phase, defaultString(p.Reason, p.ReadyCount)),
					Message:    fmt.Sprintf("Pod %s on node %s has ready=%s, restarts=%d.", p.Name, defaultString(p.NodeName, "<unscheduled>"), p.ReadyCount, p.Restarts),
					Suggestion: fmt.Sprintf("Check logs/%s/%s.log in the extracted bundle or run kubectl describe pod.", data.VM.Namespace, p.Name),
				})
			}
		}
	}

	sort.Slice(data.Pods, func(i, j int) bool {
		return data.Pods[i].CreationTimestamp > data.Pods[j].CreationTimestamp
	})

	return nil
}

func parseVMMigrations(raw, vmName string, data *VMInspectorData, report *DiagnosticReport, migrationNames map[string]struct{}) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name              string `json:"name"`
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			Spec struct {
				VMIName string `json:"vmiName"`
			} `json:"spec"`
			Status struct {
				Phase          string `json:"phase"`
				MigrationState struct {
					SourceNode    string `json:"sourceNode"`
					TargetNode    string `json:"targetNode"`
					SourcePod     string `json:"sourcePod"`
					TargetPod     string `json:"targetPod"`
					Completed     bool   `json:"completed"`
					Failed        bool   `json:"failed"`
					FailureReason string `json:"failureReason"`
				} `json:"migrationState"`
			} `json:"status"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	for _, item := range list.Items {
		if item.Spec.VMIName != vmName {
			continue
		}
		migrationNames[item.Metadata.Name] = struct{}{}
		m := VMMigrationInfo{
			Name:              item.Metadata.Name,
			Phase:             item.Status.Phase,
			CreationTimestamp: item.Metadata.CreationTimestamp,
			SourceNode:        item.Status.MigrationState.SourceNode,
			TargetNode:        item.Status.MigrationState.TargetNode,
			SourcePod:         item.Status.MigrationState.SourcePod,
			TargetPod:         item.Status.MigrationState.TargetPod,
			Completed:         item.Status.MigrationState.Completed,
			Failed:            item.Status.MigrationState.Failed || strings.EqualFold(item.Status.Phase, "Failed"),
			FailureReason:     item.Status.MigrationState.FailureReason,
		}
		data.Migrations = append(data.Migrations, m)
	}

	sort.Slice(data.Migrations, func(i, j int) bool {
		return data.Migrations[i].CreationTimestamp > data.Migrations[j].CreationTimestamp
	})

	failedCount := 0
	for _, m := range data.Migrations {
		if m.Failed {
			failedCount++
		}
	}
	if failedCount > 0 {
		latest := data.Migrations[0]
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityWarning,
			Category:   "migration",
			Resource:   fmt.Sprintf("vmim/%s/%s", data.VM.Namespace, latest.Name),
			Title:      fmt.Sprintf("%d of %d VM migrations failed", failedCount, len(data.Migrations)),
			Message:    defaultString(latest.FailureReason, fmt.Sprintf("Latest migration %s phase=%s (%s -> %s)", latest.Name, latest.Phase, latest.SourceNode, latest.TargetNode)),
			Suggestion: "Use the Live Migration tab to verify nodeSelector/node label compatibility across nodes.",
		})
	}

	return nil
}

func linkVMStorage(
	volSpecs []rawVMVolumeSpec,
	namespace string,
	pvcsRaw string,
	scsRaw string,
	vmImagesRaw string,
	lhVolsRaw string,
	lhReplicasRaw string,
	data *VMInspectorData,
	report *DiagnosticReport,
	pvcNames map[string]struct{},
) {
	type pvcItem struct {
		Name         string
		Phase        string
		StorageClass string
		VolumeName   string
		Capacity     string
	}
	pvcMap := map[string]pvcItem{}
	if strings.TrimSpace(pvcsRaw) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
				Spec struct {
					StorageClassName string `json:"storageClassName"`
					VolumeName       string `json:"volumeName"`
				} `json:"spec"`
				Status struct {
					Phase    string            `json:"phase"`
					Capacity map[string]string `json:"capacity"`
				} `json:"status"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(pvcsRaw), &list); err == nil {
			for _, item := range list.Items {
				pvcMap[item.Metadata.Name] = pvcItem{
					Name:         item.Metadata.Name,
					Phase:        item.Status.Phase,
					StorageClass: item.Spec.StorageClassName,
					VolumeName:   item.Spec.VolumeName,
					Capacity:     item.Status.Capacity["storage"],
				}
			}
		}
	}

	// StorageClass -> backingImage parameter map
	scBackingImage := map[string]string{}
	if strings.TrimSpace(scsRaw) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
				Parameters map[string]string `json:"parameters"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(scsRaw), &list); err == nil {
			for _, item := range list.Items {
				if bi := item.Parameters["backingImage"]; bi != "" {
					scBackingImage[item.Metadata.Name] = bi
				}
			}
		}
	}

	// VirtualMachineImage indexed by status.storageClassName (and fallback "longhorn-<name>")
	vmImageBySC := map[string]VMImageInfo{}
	if strings.TrimSpace(vmImagesRaw) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
				Spec struct {
					DisplayName string `json:"displayName"`
					Backend     string `json:"backend"`
				} `json:"spec"`
				Status struct {
					StorageClassName string          `json:"storageClassName"`
					Progress         int             `json:"progress"`
					Size             int64           `json:"size"`
					VirtualSize      int64           `json:"virtualSize"`
					Conditions       []KubeCondition `json:"conditions"`
				} `json:"status"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(vmImagesRaw), &list); err == nil {
			for _, item := range list.Items {
				imported := false
				for _, c := range item.Status.Conditions {
					if c.Type == "Imported" && strings.EqualFold(c.Status, "True") {
						imported = true
					}
				}
				info := VMImageInfo{
					Namespace:   item.Metadata.Namespace,
					Name:        item.Metadata.Name,
					DisplayName: defaultString(item.Spec.DisplayName, item.Metadata.Name),
					Backend:     item.Spec.Backend,
					Progress:    item.Status.Progress,
					Imported:    imported,
					Size:        item.Status.Size,
					VirtualSize: item.Status.VirtualSize,
				}
				if item.Status.StorageClassName != "" {
					info.BackingImage = scBackingImage[item.Status.StorageClassName]
					vmImageBySC[item.Status.StorageClassName] = info
				} else {
					fallbackSC := "longhorn-" + item.Metadata.Name
					info.BackingImage = scBackingImage[fallbackSC]
					vmImageBySC[fallbackSC] = info
				}
			}
		}
	}

	// Longhorn Replicas grouped by volumeName
	replicasByVol := map[string][]VMVolumeReplicaInfo{}
	if strings.TrimSpace(lhReplicasRaw) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
				Spec struct {
					VolumeName        string `json:"volumeName"`
					NodeID            string `json:"nodeID"`
					DesireState       string `json:"desireState"`
					DiskPath          string `json:"diskPath"`
					DataDirectoryName string `json:"dataDirectoryName"`
					FailedAt          string `json:"failedAt"`
				} `json:"spec"`
				Status struct {
					CurrentState        string `json:"currentState"`
					InstanceManagerName string `json:"instanceManagerName"`
				} `json:"status"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(lhReplicasRaw), &list); err == nil {
			for _, item := range list.Items {
				if item.Spec.VolumeName == "" {
					continue
				}
				dataPath := ""
				diskPath := strings.TrimRight(item.Spec.DiskPath, "/")
				if diskPath != "" && item.Spec.DataDirectoryName != "" {
					dataPath = fmt.Sprintf("%s/replicas/%s", diskPath, item.Spec.DataDirectoryName)
				} else if diskPath != "" {
					dataPath = diskPath
				}
				replicasByVol[item.Spec.VolumeName] = append(replicasByVol[item.Spec.VolumeName], VMVolumeReplicaInfo{
					Name:                item.Metadata.Name,
					NodeID:              item.Spec.NodeID,
					DesireState:         item.Spec.DesireState,
					CurrentState:        item.Status.CurrentState,
					InstanceManagerName: item.Status.InstanceManagerName,
					DiskPath:            item.Spec.DiskPath,
					DataDirectoryName:   item.Spec.DataDirectoryName,
					DataPath:            dataPath,
					FailedAt:            item.Spec.FailedAt,
				})
			}
			for volName := range replicasByVol {
				sort.Slice(replicasByVol[volName], func(i, j int) bool {
					return replicasByVol[volName][i].NodeID < replicasByVol[volName][j].NodeID
				})
			}
		}
	}

	type lhItem struct {
		Name             string
		State            string
		Robustness       string
		CurrentNodeID    string
		NumberOfReplicas int
		AccessMode       string
		DataEngine       string
		DataLocality     string
		Migratable       *bool
		Encrypted        bool
		ActualSize       int64
		BackingImage     string
		Frontend         string
		EngineImage      string
	}
	lhByName := map[string]lhItem{}
	lhByPVC := map[string]lhItem{}
	if strings.TrimSpace(lhVolsRaw) != "" {
		var list struct {
			Items []struct {
				Metadata struct {
					Name string `json:"name"`
				} `json:"metadata"`
				Spec struct {
					NumberOfReplicas int    `json:"numberOfReplicas"`
					AccessMode       string `json:"accessMode"`
					DataEngine       string `json:"dataEngine"`
					DataLocality     string `json:"dataLocality"`
					Migratable       *bool  `json:"migratable"`
					Encrypted        bool   `json:"encrypted"`
					BackingImage     string `json:"backingImage"`
					Frontend         string `json:"frontend"`
					Image            string `json:"image"`
				} `json:"spec"`
				Status struct {
					State            string `json:"state"`
					Robustness       string `json:"robustness"`
					CurrentNodeID    string `json:"currentNodeID"`
					ActualSize       int64  `json:"actualSize"`
					CurrentImage     string `json:"currentImage"`
					KubernetesStatus struct {
						Namespace string `json:"namespace"`
						PVCName   string `json:"pvcName"`
					} `json:"kubernetesStatus"`
				} `json:"status"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(lhVolsRaw), &list); err == nil {
			for _, item := range list.Items {
				engImg := item.Status.CurrentImage
				if engImg == "" {
					engImg = item.Spec.Image
				}
				lh := lhItem{
					Name:             item.Metadata.Name,
					State:            item.Status.State,
					Robustness:       item.Status.Robustness,
					CurrentNodeID:    item.Status.CurrentNodeID,
					NumberOfReplicas: item.Spec.NumberOfReplicas,
					AccessMode:       item.Spec.AccessMode,
					DataEngine:       item.Spec.DataEngine,
					DataLocality:     item.Spec.DataLocality,
					Migratable:       item.Spec.Migratable,
					Encrypted:        item.Spec.Encrypted,
					ActualSize:       item.Status.ActualSize,
					BackingImage:     item.Spec.BackingImage,
					Frontend:         item.Spec.Frontend,
					EngineImage:      engImg,
				}
				lhByName[lh.Name] = lh
				if item.Status.KubernetesStatus.Namespace == namespace && item.Status.KubernetesStatus.PVCName != "" {
					lhByPVC[item.Status.KubernetesStatus.PVCName] = lh
				}
			}
		}
	}

	for _, vs := range volSpecs {
		chain := VMVolumeChain{DiskName: vs.Name, SourceType: "other"}
		switch {
		case vs.PersistentVolumeClaim != nil:
			chain.SourceType = "pvc"
			chain.PVCName = vs.PersistentVolumeClaim.ClaimName
		case vs.DataVolume != nil:
			chain.SourceType = "dataVolume"
			chain.PVCName = vs.DataVolume.Name
		case vs.ContainerDisk != nil:
			chain.SourceType = "containerDisk"
		case vs.CloudInitNoCloud != nil || vs.CloudInitConfigDrive != nil:
			chain.SourceType = "cloudInit"
		}

		if chain.PVCName != "" {
			pvcNames[chain.PVCName] = struct{}{}
			if pvc, ok := pvcMap[chain.PVCName]; ok {
				chain.PVCPhase = pvc.Phase
				chain.StorageClass = pvc.StorageClass
				chain.Capacity = pvc.Capacity
				chain.PVName = pvc.VolumeName
			} else {
				chain.PVCPhase = "Missing"
				report.Findings = append(report.Findings, Finding{
					Severity:   SeverityCritical,
					Category:   "storage",
					Resource:   fmt.Sprintf("pvc/%s/%s", namespace, chain.PVCName),
					Title:      fmt.Sprintf("Referenced PVC %s not found", chain.PVCName),
					Message:    fmt.Sprintf("VM disk %q references PVC %s/%s which does not exist.", chain.DiskName, namespace, chain.PVCName),
					Suggestion: "Verify whether the PVC was deleted or failed to be created from volumeClaimTemplates.",
				})
			}

			if chain.StorageClass != "" {
				if img, ok := vmImageBySC[chain.StorageClass]; ok {
					imgCopy := img
					chain.VMImage = &imgCopy
				} else if bi := scBackingImage[chain.StorageClass]; bi != "" {
					// VirtualMachineImage CR may live in an uncollected namespace; still surface its backingImage
					chain.VMImage = &VMImageInfo{BackingImage: bi}
				}
			}

			if chain.PVCPhase != "" && chain.PVCPhase != "Bound" && chain.PVCPhase != "Missing" {
				report.Findings = append(report.Findings, Finding{
					Severity:   SeverityCritical,
					Category:   "storage",
					Resource:   fmt.Sprintf("pvc/%s/%s", namespace, chain.PVCName),
					Title:      fmt.Sprintf("PVC %s is %s (not Bound)", chain.PVCName, chain.PVCPhase),
					Message:    fmt.Sprintf("VM disk %q cannot attach while PVC phase is %s.", chain.DiskName, chain.PVCPhase),
					Suggestion: "Check StorageClass, Longhorn CSI provisioner logs, and PVC events.",
				})
			}

			var lh lhItem
			var foundLH bool
			if chain.PVName != "" {
				lh, foundLH = lhByName[chain.PVName]
			}
			if !foundLH {
				lh, foundLH = lhByPVC[chain.PVCName]
			}
			if !foundLH && chain.StorageClass != "" && !strings.Contains(strings.ToLower(chain.StorageClass), "longhorn") {
				chain.IsThirdPartyCSI = true
			}
			if foundLH {
				chain.LonghornVolumeName = lh.Name
				chain.LonghornState = lh.State
				chain.LonghornRobustness = lh.Robustness
				chain.CurrentNodeID = lh.CurrentNodeID
				chain.NumberOfReplicas = lh.NumberOfReplicas
				chain.AccessMode = lh.AccessMode
				chain.DataEngine = lh.DataEngine
				chain.DataLocality = lh.DataLocality
				chain.Migratable = lh.Migratable
				chain.Encrypted = lh.Encrypted
				chain.ActualSize = lh.ActualSize
				chain.BackingImage = lh.BackingImage
				chain.Frontend = lh.Frontend
				chain.EngineImage = lh.EngineImage
				if reps := replicasByVol[lh.Name]; len(reps) > 0 {
					chain.Replicas = reps
				}
				if chain.VMImage == nil && lh.BackingImage != "" {
					chain.VMImage = &VMImageInfo{BackingImage: lh.BackingImage}
				}

				rob := strings.ToLower(lh.Robustness)
				if rob == "faulted" {
					report.Findings = append(report.Findings, Finding{
						Severity:   SeverityCritical,
						Category:   "storage",
						Resource:   "longhorn-volume/" + lh.Name,
						Title:      fmt.Sprintf("Attached Longhorn volume %s is Faulted", lh.Name),
						Message:    fmt.Sprintf("Disk %q (PVC %s) maps to faulted Longhorn volume %s.", chain.DiskName, chain.PVCName, lh.Name),
						Suggestion: "Check replicas and instance-manager logs in longhorn-system.",
					})
				} else if rob == "degraded" {
					report.Findings = append(report.Findings, Finding{
						Severity:   SeverityWarning,
						Category:   "storage",
						Resource:   "longhorn-volume/" + lh.Name,
						Title:      fmt.Sprintf("Attached Longhorn volume %s is Degraded", lh.Name),
						Message:    fmt.Sprintf("Disk %q (PVC %s) is running with degraded replicas on node %s.", chain.DiskName, chain.PVCName, defaultString(lh.CurrentNodeID, "-")),
						Suggestion: "Check Longhorn node disk space and replica rebuild status.",
					})
				}
			}
		}

		data.Volumes = append(data.Volumes, chain)
	}
}

func linkVMNetworks(
	netSpecs []rawVMNetworkSpec,
	namespace string,
	nadsRaw string,
	data *VMInspectorData,
	report *DiagnosticReport,
) {
	type nadParsed struct {
		Bridge string
		VlanID *int
	}
	nadMap := map[string]nadParsed{}
	nadQuerySucceeded := strings.TrimSpace(nadsRaw) != ""

	if nadQuerySucceeded {
		var list struct {
			Items []struct {
				Metadata struct {
					Name      string `json:"name"`
					Namespace string `json:"namespace"`
				} `json:"metadata"`
				Spec struct {
					Config string `json:"config"`
				} `json:"spec"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(nadsRaw), &list); err == nil {
			for _, item := range list.Items {
				var cfg struct {
					Bridge string `json:"bridge"`
					Vlan   *int   `json:"vlan"`
				}
				_ = json.Unmarshal([]byte(item.Spec.Config), &cfg)
				key := fmt.Sprintf("%s/%s", item.Metadata.Namespace, item.Metadata.Name)
				nadMap[key] = nadParsed{Bridge: cfg.Bridge, VlanID: cfg.Vlan}
			}
		}
	}

	ifaceByName := map[string]VMIInterfaceInfo{}
	for _, iface := range data.VMI.Interfaces {
		ifaceByName[iface.Name] = iface
	}

	for _, ns := range netSpecs {
		info := VMNetworkInfo{Name: ns.Name, Type: "pod"}
		if iface, ok := ifaceByName[ns.Name]; ok {
			info.MAC = iface.MAC
			info.IPAddress = iface.IPAddress
		}

		if ns.Multus != nil {
			info.Type = "multus"
			info.MultusNetworkName = ns.Multus.NetworkName
			lookupKey := ns.Multus.NetworkName
			if !strings.Contains(lookupKey, "/") {
				lookupKey = fmt.Sprintf("%s/%s", namespace, lookupKey)
			}
			if nadQuerySucceeded {
				nadNamespace := namespace
				if parts := strings.SplitN(lookupKey, "/", 2); len(parts) == 2 {
					nadNamespace = parts[0]
				}
				if nad, ok := nadMap[lookupKey]; ok {
					exists := true
					info.NADExists = &exists
					info.NADStatus = "found"
					info.Bridge = nad.Bridge
					info.VlanID = nad.VlanID
				} else if !report.BundleContext.IsNamespaceCollected(nadNamespace) {
					info.NADStatus = "not_collected"
					report.Findings = append(report.Findings, Finding{
						Severity:   SeverityInfo,
						Category:   "network",
						Resource:   "nad/" + lookupKey,
						Title:      fmt.Sprintf("NAD namespace %q was not collected in this support bundle", nadNamespace),
						Message:    fmt.Sprintf("VM network %q references Multus NAD %s, but namespace %q is not included in yamls/namespaced/ of this support bundle.", ns.Name, lookupKey, nadNamespace),
						Suggestion: fmt.Sprintf("Generate a support bundle with extra namespace %q selected, or verify the NAD on the live cluster.", nadNamespace),
					})
				} else {
					exists := false
					info.NADExists = &exists
					info.NADStatus = "missing"
					report.Findings = append(report.Findings, Finding{
						Severity:   SeverityCritical,
						Category:   "network",
						Resource:   "nad/" + lookupKey,
						Title:      fmt.Sprintf("Referenced NetworkAttachmentDefinition %s not found", lookupKey),
						Message:    fmt.Sprintf("VM network %q references Multus NAD %s which does not exist.", ns.Name, lookupKey),
						Suggestion: "Verify the NAD exists in the target namespace and matches a configured ClusterNetwork/VlanConfig.",
					})
				}
			}
		}

		data.Networks = append(data.Networks, info)
	}
}

func parseVMEvents(
	raw string,
	vmName string,
	podNames map[string]struct{},
	pvcNames map[string]struct{},
	migrationNames map[string]struct{},
	data *VMInspectorData,
	report *DiagnosticReport,
) error {
	var list struct {
		Items []struct {
			Type     string `json:"type"`
			Reason   string `json:"reason"`
			Message  string `json:"message"`
			Count    int    `json:"count"`
			Metadata struct {
				CreationTimestamp string `json:"creationTimestamp"`
			} `json:"metadata"`
			LastTimestamp  string `json:"lastTimestamp"`
			EventTime      string `json:"eventTime"`
			InvolvedObject struct {
				Kind string `json:"kind"`
				Name string `json:"name"`
			} `json:"involvedObject"`
		} `json:"items"`
	}

	if err := json.Unmarshal([]byte(raw), &list); err != nil {
		return err
	}

	matched := []VMEventInfo{}
	warningCount := 0
	for _, item := range list.Items {
		objName := item.InvolvedObject.Name
		relevant := objName == vmName
		if !relevant {
			_, relevant = podNames[objName]
		}
		if !relevant {
			_, relevant = pvcNames[objName]
		}
		if !relevant {
			_, relevant = migrationNames[objName]
		}
		if !relevant {
			continue
		}

		ts := item.LastTimestamp
		if ts == "" {
			ts = item.EventTime
		}
		if ts == "" {
			ts = item.Metadata.CreationTimestamp
		}
		cnt := item.Count
		if cnt == 0 {
			cnt = 1
		}
		if strings.EqualFold(item.Type, "Warning") {
			warningCount++
		}
		matched = append(matched, VMEventInfo{
			Type:          item.Type,
			Reason:        item.Reason,
			InvolvedKind:  item.InvolvedObject.Kind,
			InvolvedName:  objName,
			Message:       strings.TrimSpace(item.Message),
			Count:         cnt,
			LastTimestamp: ts,
		})
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].LastTimestamp > matched[j].LastTimestamp
	})

	if len(matched) > maxVMEvents {
		data.Events = matched[:maxVMEvents]
	} else {
		data.Events = matched
	}

	if warningCount > 0 {
		report.Findings = append(report.Findings, Finding{
			Severity:   SeverityInfo,
			Category:   "event",
			Resource:   fmt.Sprintf("vm/%s/%s", data.VM.Namespace, data.VM.Name),
			Title:      fmt.Sprintf("%d Warning events associated with this VM", warningCount),
			Message:    "Review the VM Events table for scheduling, volume attachment, or migration warnings.",
			Suggestion: "Correlate event timestamps with virt-launcher and virt-handler logs.",
		})
	}

	return nil
}

func parseKubeVirtConfig(raw string) *KubeVirtConfigInfo {
	var kv struct {
		Spec struct {
			Configuration struct {
				CPUModel   string `json:"cpuModel"`
				Migrations struct {
					AllowAutoConverge *bool `json:"allowAutoConverge"`
					AllowPostCopy     *bool `json:"allowPostCopy"`
				} `json:"migrations"`
			} `json:"configuration"`
		} `json:"spec"`
	}
	if err := json.Unmarshal([]byte(raw), &kv); err != nil {
		return nil
	}
	return &KubeVirtConfigInfo{
		CPUModel:          kv.Spec.Configuration.CPUModel,
		AllowAutoConverge: kv.Spec.Configuration.Migrations.AllowAutoConverge,
		AllowPostCopy:     kv.Spec.Configuration.Migrations.AllowPostCopy,
	}
}

func buildVMSummaryText(data *VMInspectorData, counts FindingCounts) string {
	node := "unscheduled"
	if data.VMI.Exists && data.VMI.NodeName != "" {
		node = data.VMI.NodeName
	}
	return fmt.Sprintf(
		"VM %s/%s is %s (ready=%v, node=%s): %d pods, %d migrations, %d volumes, %d networks, %d events (%d critical, %d warning findings).",
		data.VM.Namespace, data.VM.Name, data.VM.PrintableStatus, data.VM.Ready, node,
		len(data.Pods), len(data.Migrations), len(data.Volumes), len(data.Networks), len(data.Events),
		counts.Critical, counts.Warning,
	)
}

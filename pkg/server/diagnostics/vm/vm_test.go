package vm

import (
	"fmt"
	"github.com/Yu-Jack/sim-gui/pkg/server/diagnostics/common"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Yu-Jack/sim-gui/pkg/server/model"
)

func TestRunVMInspector_FullChainAndFindings(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachine.kubevirt.io web-01 -n default -o json": {
				Stdout: `{
					"metadata": {"name": "web-01", "namespace": "default"},
					"spec": {
						"runStrategy": "RerunOnFailure",
						"template": {
							"spec": {
								"domain": {
									"cpu": {"cores": 4, "sockets": 1},
									"memory": {"guest": "8Gi"}
								},
								"volumes": [
									{"name": "disk-0", "persistentVolumeClaim": {"claimName": "web-01-disk-0"}},
									{"name": "cloudinitdisk", "cloudInitNoCloud": {}}
								],
								"networks": [
									{"name": "nic-1", "multus": {"networkName": "default/vlan100"}}
								]
							}
						}
					},
					"status": {
						"printableStatus": "Running",
						"ready": true,
						"conditions": [{"type": "Ready", "status": "True"}]
					}
				}`,
			},
			"kubectl get virtualmachineinstance.kubevirt.io web-01 -n default -o json": {
				Stdout: `{
					"status": {
						"phase": "Running",
						"nodeName": "node-1",
						"guestOSInfo": {"prettyName": "Ubuntu 24.04 LTS"},
						"interfaces": [{"name": "nic-1", "ipAddress": "10.0.100.25", "mac": "52:54:00:aa:bb:cc"}],
						"migrationState": {"sourceNode": "node-1", "targetNode": "node-2", "failed": true, "completed": true}
					}
				}`,
			},
			"kubectl get pods -n default -l harvesterhci.io/vmName=web-01 -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "virt-launcher-web-01-abc", "creationTimestamp": "2026-09-24T10:00:00Z"},
						"spec": {"nodeName": "node-1"},
						"status": {
							"phase": "Running",
							"podIP": "10.42.0.15",
							"containerStatuses": [{"ready": true, "restartCount": 0}]
						}
					}]
				}`,
			},
			"kubectl get pods -n default -l vm.kubevirt.io/name=web-01 -o json": {
				Stdout: `{"items": []}`,
			},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -n default -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "web-01-mig-1", "creationTimestamp": "2026-09-24T11:00:00Z"},
						"spec": {"vmiName": "web-01"},
						"status": {
							"phase": "Failed",
							"migrationState": {
								"sourceNode": "node-1",
								"targetNode": "node-2",
								"sourcePod": "virt-launcher-web-01-abc",
								"targetPod": "virt-launcher-web-01-xyz",
								"failed": true,
								"failureReason": "incompatible CPU features"
							}
						}
					}]
				}`,
			},
			"kubectl get pvc -n default -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "web-01-disk-0"},
						"spec": {"storageClassName": "longhorn-image-ubuntu", "volumeName": "pvc-12345"},
						"status": {"phase": "Bound", "capacity": {"storage": "40Gi"}}
					}]
				}`,
			},
			"kubectl get storageclass -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "longhorn-image-ubuntu"},
						"parameters": {"backingImage": "vmi-ubuntu-24"}
					}]
				}`,
			},
			"kubectl get virtualmachineimages.harvesterhci.io -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "image-ubuntu", "namespace": "harvester-public"},
						"spec": {"displayName": "ubuntu-24.04.qcow2", "backend": "backingimage"},
						"status": {
							"storageClassName": "longhorn-image-ubuntu",
							"progress": 100,
							"size": 536870912,
							"conditions": [{"type": "Imported", "status": "True"}]
						}
					}]
				}`,
			},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "pvc-12345"},
						"spec": {
							"numberOfReplicas": 3,
							"accessMode": "rwx",
							"dataEngine": "v1",
							"dataLocality": "best-effort",
							"migratable": true,
							"backingImage": "vmi-ubuntu-24"
						},
						"status": {
							"state": "attached",
							"robustness": "degraded",
							"currentNodeID": "node-1",
							"actualSize": 1073741824,
							"kubernetesStatus": {"namespace": "default", "pvcName": "web-01-disk-0"}
						}
					}]
				}`,
			},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "pvc-12345-r-1"},
						"spec": {
							"volumeName": "pvc-12345",
							"nodeID": "node-1",
							"desireState": "running",
							"diskPath": "/var/lib/harvester/defaultdisk",
							"dataDirectoryName": "pvc-12345-abc123"
						},
						"status": {"currentState": "running", "instanceManagerName": "instance-manager-1"}
					}]
				}`,
			},
			"kubectl get network-attachment-definitions.k8s.cni.cncf.io -A -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "vlan100", "namespace": "default"},
						"spec": {"config": "{\"cniVersion\":\"0.3.1\",\"type\":\"bridge\",\"bridge\":\"mgmt-br\",\"vlan\":100}"}
					}]
				}`,
			},
			"kubectl get events -n default -o json": {
				Stdout: `{
					"items": [
						{
							"type": "Warning",
							"reason": "MigrationFailed",
							"message": "Target pod unschedulable",
							"count": 2,
							"lastTimestamp": "2026-09-24T11:05:00Z",
							"involvedObject": {"kind": "VirtualMachineInstanceMigration", "name": "web-01-mig-1"}
						},
						{
							"type": "Warning",
							"reason": "Unrelated",
							"message": "Should be ignored",
							"count": 1,
							"lastTimestamp": "2026-09-24T11:06:00Z",
							"involvedObject": {"kind": "Pod", "name": "other-vm-pod"}
						}
					]
				}`,
			},
		},
	}

	report, err := RunVMInspector(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "sample-ws", "default", "web-01")
	if err != nil {
		t.Fatalf("RunVMInspector failed: %v", err)
	}

	if report.Status != common.HealthStatusDegraded {
		t.Errorf("expected status degraded, got %q (findings=%+v)", report.Status, report.Findings)
	}

	vmData, ok := report.Data.(*VMInspectorData)
	if !ok {
		t.Fatalf("expected *VMInspectorData, got %T", report.Data)
	}
	if vmData.VM.CPUCores != 4 || vmData.VM.Memory != "8Gi" {
		t.Errorf("unexpected compute spec: cores=%d mem=%s", vmData.VM.CPUCores, vmData.VM.Memory)
	}
	if len(vmData.Volumes) != 2 || vmData.Volumes[0].LonghornVolumeName != "pvc-12345" || vmData.Volumes[0].LonghornRobustness != "degraded" {
		t.Errorf("unexpected volume chain: %+v", vmData.Volumes)
	}
	if vmData.Volumes[0].VMImage == nil || vmData.Volumes[0].VMImage.DisplayName != "ubuntu-24.04.qcow2" || !vmData.Volumes[0].VMImage.Imported {
		t.Errorf("expected linked VMImage ubuntu-24.04.qcow2, got %+v", vmData.Volumes[0].VMImage)
	}
	if vmData.Volumes[0].AccessMode != "rwx" || vmData.Volumes[0].DataEngine != "v1" || len(vmData.Volumes[0].Replicas) != 1 {
		t.Errorf("expected enriched Longhorn volume details and replicas, got %+v", vmData.Volumes[0])
	}
	if vmData.Volumes[0].Replicas[0].DataPath != "/var/lib/harvester/defaultdisk/replicas/pvc-12345-abc123" {
		t.Errorf("unexpected replica dataPath: %q", vmData.Volumes[0].Replicas[0].DataPath)
	}
	if len(vmData.Networks) != 1 || vmData.Networks[0].Bridge != "mgmt-br" || vmData.Networks[0].VlanID == nil || *vmData.Networks[0].VlanID != 100 {
		t.Errorf("unexpected networks: %+v", vmData.Networks)
	}
	if len(vmData.Events) != 1 || vmData.Events[0].InvolvedName != "web-01-mig-1" {
		t.Errorf("expected exactly 1 filtered event, got %+v", vmData.Events)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"# Harvester Diagnostics: vm", "web-01", "pvc-12345", "mgmt-br (VLAN 100)", "web-01-mig-1"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}

func TestRunVMInspector_StoppedVMIsHealthy(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachine.kubevirt.io stopped-vm -n default -o json": {
				Stdout: `{
					"metadata": {"name": "stopped-vm", "namespace": "default"},
					"spec": {"runStrategy": "Halted", "template": {"spec": {"volumes": [], "networks": []}}},
					"status": {"printableStatus": "Stopped", "ready": false}
				}`,
			},
			"kubectl get virtualmachineinstance.kubevirt.io stopped-vm -n default -o json": {
				Stderr: "NotFound",
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get pods -n default -l harvesterhci.io/vmName=stopped-vm -o json":    {Stdout: `{"items": []}`},
			"kubectl get pods -n default -l vm.kubevirt.io/name=stopped-vm -o json":       {Stdout: `{"items": []}`},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -n default -o json": {Stdout: `{"items": []}`},
			"kubectl get pvc -n default -o json":                                          {Stdout: `{"items": []}`},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json":                  {Stdout: `{"items": []}`},
			"kubectl get network-attachment-definitions.k8s.cni.cncf.io -A -o json":       {Stdout: `{"items": []}`},
			"kubectl get events -n default -o json":                                       {Stdout: `{"items": []}`},
		},
	}

	report, err := RunVMInspector(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "ws", "default", "stopped-vm")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if report.Status != common.HealthStatusHealthy {
		t.Errorf("expected stopped VM to be healthy, got %q (findings=%+v)", report.Status, report.Findings)
	}
	vmData := report.Data.(*VMInspectorData)
	if vmData.Events == nil {
		t.Errorf("expected non-nil empty Events slice so JSON encodes as [] instead of null")
	}
}

func TestListVMInventory_OnlyNamespacesWithVMs(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachines.kubevirt.io -A -o json": {
				Stdout: `{
					"items": [
						{"metadata": {"namespace": "prod", "name": "vm-b"}},
						{"metadata": {"namespace": "default", "name": "vm-1"}},
						{"metadata": {"namespace": "prod", "name": "vm-a"}}
					]
				}`,
			},
		},
	}

	inv, err := ListVMInventory(exec)
	if err != nil {
		t.Fatalf("ListVMInventory failed: %v", err)
	}
	if len(inv.Namespaces) != 2 || inv.Namespaces[0] != "default" || inv.Namespaces[1] != "prod" {
		t.Fatalf("unexpected namespaces: %v", inv.Namespaces)
	}
	if len(inv.VMsByNamespace["prod"]) != 2 || inv.VMsByNamespace["prod"][0] != "vm-a" {
		t.Fatalf("unexpected prod VMs: %v", inv.VMsByNamespace["prod"])
	}
}

func TestListMigrationVMInventory_DeduplicatesFromVMIMs(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -A -o json": {
				Stdout: `{
					"items": [
						{"metadata": {"namespace": "prod"}, "spec": {"vmiName": "vm-b"}},
						{"metadata": {"namespace": "prod"}, "spec": {"vmiName": "vm-b"}},
						{"metadata": {"namespace": "default"}, "spec": {"vmiName": "vm-1"}},
						{"metadata": {"namespace": "prod"}, "spec": {"vmiName": "vm-a"}}
					]
				}`,
			},
		},
	}

	inv, err := ListMigrationVMInventory(exec)
	if err != nil {
		t.Fatalf("ListMigrationVMInventory failed: %v", err)
	}
	if len(inv.Namespaces) != 2 || inv.Namespaces[0] != "default" || inv.Namespaces[1] != "prod" {
		t.Fatalf("unexpected namespaces: %v", inv.Namespaces)
	}
	if len(inv.VMsByNamespace["prod"]) != 2 || inv.VMsByNamespace["prod"][0] != "vm-a" || inv.VMsByNamespace["prod"][1] != "vm-b" {
		t.Fatalf("unexpected deduplicated prod VMs: %v", inv.VMsByNamespace["prod"])
	}
	if inv.TotalMigrations != 4 {
		t.Fatalf("expected totalMigrations=4, got %d", inv.TotalMigrations)
	}
}

func TestRunVMInspector_UncollectedNADNamespaceIsNotCritical(t *testing.T) {
	tmpDir := t.TempDir()
	// Simulate a support bundle that collected "default" and "app-ns", NOT "infrastructure"
	for _, ns := range []string{"default", "app-ns"} {
		if err := os.MkdirAll(filepath.Join(tmpDir, "supportbundle_1", "yamls", "namespaced", ns), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachine.kubevirt.io vm-1 -n app-ns -o json": {
				Stdout: `{
					"metadata": {"name": "vm-1", "namespace": "app-ns"},
					"spec": {
						"runStrategy": "RerunOnFailure",
						"template": {
							"spec": {
								"volumes": [],
								"networks": [{"name": "nic-0", "multus": {"networkName": "net-ns/vlan-10"}}]
							}
						}
					},
					"status": {"printableStatus": "Running", "ready": true}
				}`,
			},
			"kubectl get virtualmachineinstance.kubevirt.io vm-1 -n app-ns -o json": {
				Stdout: `{"status": {"phase": "Running", "nodeName": "node-1"}}`,
			},
			"kubectl get pods -n app-ns -l harvesterhci.io/vmName=vm-1 -o json":          {Stdout: `{"items": []}`},
			"kubectl get pods -n app-ns -l vm.kubevirt.io/name=vm-1 -o json":             {Stdout: `{"items": []}`},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -n app-ns -o json": {Stdout: `{"items": []}`},
			"kubectl get pvc -n app-ns -o json":                                          {Stdout: `{"items": []}`},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json":                 {Stdout: `{"items": []}`},
			"kubectl get network-attachment-definitions.k8s.cni.cncf.io -A -o json":      {Stdout: `{"items": []}`},
			"kubectl get events -n app-ns -o json":                                       {Stdout: `{"items": []}`},
		},
	}

	report, err := RunVMInspector(exec, model.Version{
		ID:   "v1",
		Type: model.VersionTypeSupportBundle,
		Path: tmpDir,
	}, "sample-ws", "app-ns", "vm-1")
	if err != nil {
		t.Fatalf("RunVMInspector failed: %v", err)
	}
	if report.Status != common.HealthStatusHealthy || report.Counts.Critical != 0 {
		t.Fatalf("expected healthy (0 critical) when NAD namespace is uncollected, got status=%q findings=%+v", report.Status, report.Findings)
	}
	vmData := report.Data.(*VMInspectorData)
	if len(vmData.Networks) != 1 || vmData.Networks[0].NADStatus != "not_collected" {
		t.Fatalf("expected nadStatus=not_collected, got %+v", vmData.Networks)
	}
}

func TestRunVMInspector_QueryFailuresProduceWarningsNotFalseCritical(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachine.kubevirt.io vm-1 -n default -o json": {
				Stdout: `{
					"metadata": {"name": "vm-1", "namespace": "default"},
					"spec": {
						"runStrategy": "Always",
						"template": {
							"spec": {
								"volumes": [{"name": "disk-0", "persistentVolumeClaim": {"claimName": "pvc-1"}}],
								"networks": []
							}
						}
					},
					"status": {"printableStatus": "Running", "ready": true}
				}`,
			},
			// Transient/connection failure (NOT NotFound) for VMI and PVC
			"kubectl get virtualmachineinstance.kubevirt.io vm-1 -n default -o json": {
				Stderr: "connection refused",
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get pods -n default -l harvesterhci.io/vmName=vm-1 -o json":          {Stdout: `{"items": []}`},
			"kubectl get pods -n default -l vm.kubevirt.io/name=vm-1 -o json":             {Stdout: `{"items": []}`},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -n default -o json": {Stdout: `{"items": []}`},
			"kubectl get pvc -n default -o json": {
				Stderr: "apiserver timeout",
				Err:    fmt.Errorf("exit status 1"),
			},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json":           {Stdout: `{"items": []}`},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json":          {Stdout: `{"items": []}`},
			"kubectl get network-attachment-definitions.k8s.cni.cncf.io -A -o json": {Stdout: `{"items": []}`},
			"kubectl get events -n default -o json":                                {Stdout: `{"items": []}`},
		},
	}

	report, err := RunVMInspector(exec, model.Version{ID: "v1", Type: model.VersionTypeRuntime}, "ws", "default", "vm-1")
	if err != nil {
		t.Fatalf("RunVMInspector failed: %v", err)
	}
	if report.Counts.Critical != 0 {
		t.Fatalf("expected 0 critical findings on query errors, got %d: %+v", report.Counts.Critical, report.Findings)
	}
	if report.Status != common.HealthStatusUnknown {
		t.Fatalf("expected unknown status when warnings present, got %q", report.Status)
	}
	if len(report.Warnings) < 2 {
		t.Fatalf("expected warnings for vmi and pvc query errors, got %v", report.Warnings)
	}
	vmData := report.Data.(*VMInspectorData)
	if len(vmData.Volumes) != 1 || vmData.Volumes[0].PVCPhase != "Unknown" {
		t.Fatalf("expected PVCPhase=Unknown on PVC query failure, got %+v", vmData.Volumes)
	}
}

func TestRunVMInspector_HostDevicesSRIOVvGPUAndNetwork(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachine.kubevirt.io gpu-vm -n default -o json": {
				Stdout: `{
					"metadata": {
						"name": "gpu-vm",
						"namespace": "default",
						"annotations": {
							"harvesterhci.io/deviceAllocationDetails": "{\"hostdevices\":{\"nvidia.com/NVIDIA_A2-2A\":[\"node1-000008005\"],\"intel.com/E810_VF\":[\"node1-000004010\"]}}"
						}
					},
					"spec": {
						"runStrategy": "Always",
						"template": {
							"spec": {
								"domain": {
									"devices": {
										"hostDevices": [
											{"name": "node1-000008004", "deviceName": "nvidia.com/NVIDIA_A2-2A"},
											{"name": "node1-000004010", "deviceName": "intel.com/E810_VF"}
										]
									}
								},
								"volumes": [],
								"networks": []
							}
						}
					},
					"status": {"printableStatus": "Running", "ready": true}
				}`,
			},
			"kubectl get virtualmachineinstance.kubevirt.io gpu-vm -n default -o json": {
				Stdout: `{"status": {"phase": "Running", "nodeName": "node1"}}`,
			},
			"kubectl get kubevirt.kubevirt.io kubevirt -n harvester-system -o json": {
				Stdout: `{
					"spec": {
						"configuration": {
							"permittedHostDevices": {
								"pciHostDevices": [
									{"resourceName": "nvidia.com/NVIDIA_A2-2A", "pciVendorSelector": "10de:25b6", "externalResourceProvider": true},
									{"resourceName": "intel.com/E810_VF", "pciVendorSelector": "8086:1593", "externalResourceProvider": true}
								]
							}
						}
					}
				}`,
			},
			"kubectl get pods -n default -l harvesterhci.io/vmName=gpu-vm -o json":          {Stdout: `{"items": []}`},
			"kubectl get pods -n default -l vm.kubevirt.io/name=gpu-vm -o json":             {Stdout: `{"items": []}`},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -n default -o json":   {Stdout: `{"items": []}`},
			"kubectl get pvc -n default -o json":                                            {Stdout: `{"items": []}`},
			"kubectl get storageclass -o json":                                              {Stdout: `{"items": []}`},
			"kubectl get virtualmachineimages.harvesterhci.io -A -o json":                   {Stdout: `{"items": []}`},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json":                    {Stdout: `{"items": []}`},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json":                   {Stdout: `{"items": []}`},
			"kubectl get network-attachment-definitions.k8s.cni.cncf.io -A -o json":         {Stdout: `{"items": []}`},
			"kubectl get events -n default -o json":                                         {Stdout: `{"items": []}`},
			"kubectl get sriovgpudevices.devices.harvesterhci.io -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "node1-000008000"},
						"spec": {"address": "0000:08:00.0", "nodeName": "node1", "enabled": true},
						"status": {"vfAddresses": ["0000:08:00.4", "0000:08:00.5"], "vGPUDevices": ["node1-000008004", "node1-000008005"]}
					}]
				}`,
			},
			"kubectl get vgpudevices.devices.harvesterhci.io -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "node1-000008004", "labels": {"harvesterhci.io/parentSRIOVGPUDevice": "node1-000008000"}},
							"spec": {"address": "0000:08:00.4", "nodeName": "node1", "enabled": true, "parentGPUDeviceAddress": "0000:08:00.0", "vGPUTypeName": "NVIDIA A2-2A"},
							"status": {"vGPUStatus": "vGPUConfigured", "uuid": "750", "configureVGPUTypeName": "NVIDIA A2-2A"}
						},
						{
							"metadata": {"name": "node1-000008005", "labels": {"harvesterhci.io/parentSRIOVGPUDevice": "node1-000008000"}},
							"spec": {"address": "0000:08:00.5", "nodeName": "node1", "enabled": true, "parentGPUDeviceAddress": "0000:08:00.0", "vGPUTypeName": "NVIDIA A2-2A"},
							"status": {"vGPUStatus": "vGPUConfigured", "uuid": "751", "configureVGPUTypeName": "NVIDIA A2-2A"}
						}
					]
				}`,
			},
			"kubectl get sriovnetworkdevices.devices.harvesterhci.io -o json": {
				Stdout: `{
					"items": [{
						"metadata": {"name": "node1-eno50", "annotations": {"sriov.devices.harvesterhi.io/interface-name": "eno50"}},
						"spec": {"address": "0000:04:00.1", "nodeName": "node1", "numVFs": 4},
						"status": {"status": "sriovNetworkDeviceEnabled", "vfPCIDevices": ["node1-000004010"]}
					}]
				}`,
			},
			"kubectl get pcidevices.devices.harvesterhci.io -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "node1-000008004", "labels": {"harvesterhci.io/parentSRIOVGPUDevice": "node1-000008000"}, "annotations": {"pcidevice.harvesterhci.io/override-resource-name": "nvidia.com/NVIDIA_A2-2A"}},
							"status": {"address": "0000:08:00.4", "vendorId": "10de", "deviceId": "25b6", "iommuGroup": "90", "nodeName": "node1", "resourceName": "nvidia.com/NVIDIA_A2-2A", "kernelDriverInUse": "nvidia"}
						},
						{
							"metadata": {"name": "node1-000008005", "labels": {"harvesterhci.io/parentSRIOVGPUDevice": "node1-000008000"}, "annotations": {"pcidevice.harvesterhci.io/override-resource-name": "nvidia.com/NVIDIA_A2-2A"}},
							"status": {"address": "0000:08:00.5", "vendorId": "10de", "deviceId": "25b6", "iommuGroup": "91", "nodeName": "node1", "resourceName": "nvidia.com/NVIDIA_A2-2A", "kernelDriverInUse": "nvidia"}
						},
						{
							"metadata": {"name": "node1-000004010", "labels": {"harvesterhci.io/parent-sriov-network-device": "node1-eno50"}},
							"status": {"address": "0000:04:01.0", "vendorId": "8086", "deviceId": "1593", "iommuGroup": "42", "nodeName": "node1", "resourceName": "intel.com/E810_VF", "kernelDriverInUse": "vfio-pci"}
						}
					]
				}`,
			},
			"kubectl get pcideviceclaims.devices.harvesterhci.io -o json": {
				Stdout: `{
					"items": [
						{
							"metadata": {"name": "node1-000008004", "annotations": {"pcidevices.harvesterhci.io/skip-vfio-binding": "true"}, "ownerReferences": [{"kind": "PCIDevice", "name": "node1-000008004"}, {"kind": "VGPUDevice", "name": "node1-000008004"}]},
							"spec": {"address": "0000:08:00.4", "nodeName": "node1", "userName": "admin"},
							"status": {"passthroughEnabled": true}
						},
						{
							"metadata": {"name": "node1-000008005", "annotations": {"pcidevices.harvesterhci.io/skip-vfio-binding": "true"}, "ownerReferences": [{"kind": "PCIDevice", "name": "node1-000008005"}, {"kind": "VGPUDevice", "name": "node1-000008005"}]},
							"spec": {"address": "0000:08:00.5", "nodeName": "node1", "userName": "admin"},
							"status": {"passthroughEnabled": true}
						},
						{
							"metadata": {"name": "node1-000004010", "ownerReferences": [{"kind": "PCIDevice", "name": "node1-000004010"}]},
							"spec": {"address": "0000:04:01.0", "nodeName": "node1", "userName": "admin"},
							"status": {"passthroughEnabled": true}
						}
					]
				}`,
			},
			"kubectl get usbdevices.devices.harvesterhci.io -o json":      {Stdout: `{"items": []}`},
			"kubectl get usbdeviceclaims.devices.harvesterhci.io -o json": {Stdout: `{"items": []}`},
		},
	}

	report, err := RunVMInspector(exec, model.Version{ID: "v1", Type: model.VersionTypeSupportBundle}, "ws", "default", "gpu-vm")
	if err != nil {
		t.Fatalf("RunVMInspector failed: %v", err)
	}
	if report.Status != common.HealthStatusHealthy {
		t.Fatalf("expected healthy status, got %q (findings=%+v)", report.Status, report.Findings)
	}

	vmData := report.Data.(*VMInspectorData)
	if len(vmData.HostDevices) != 2 {
		t.Fatalf("expected 2 host devices, got %d", len(vmData.HostDevices))
	}

	// Device 0: SR-IOV vGPU with spec != allocated
	gpu := vmData.HostDevices[0]
	if gpu.PermittedInKubeVirt == nil || !*gpu.PermittedInKubeVirt {
		t.Errorf("expected gpu permitted in KubeVirt, got %+v", gpu.PermittedInKubeVirt)
	}
	if gpu.AllocationMatchesSpec == nil || *gpu.AllocationMatchesSpec {
		t.Errorf("expected AllocationMatchesSpec=false when spec=000008004 and alloc=000008005")
	}
	if gpu.SpecChain == nil || gpu.SpecChain.Kind != "sriov-vgpu" || gpu.SpecChain.SRIOVGPU == nil || gpu.SpecChain.SRIOVGPU.Name != "node1-000008000" {
		t.Errorf("unexpected gpu specChain: %+v", gpu.SpecChain)
	}
	if len(gpu.AllocatedChains) != 1 || gpu.AllocatedChains[0].Name != "node1-000008005" || gpu.AllocatedChains[0].VGPU == nil || gpu.AllocatedChains[0].VGPU.UUID != "751" {
		t.Errorf("unexpected gpu allocatedChains: %+v", gpu.AllocatedChains)
	}

	// Device 1: SR-IOV Network with spec == allocated
	netDev := vmData.HostDevices[1]
	if netDev.AllocationMatchesSpec == nil || !*netDev.AllocationMatchesSpec {
		t.Errorf("expected AllocationMatchesSpec=true for SR-IOV network device")
	}
	if netDev.SpecChain == nil || netDev.SpecChain.Kind != "sriov-network" || netDev.SpecChain.SRIOVNetwork == nil || netDev.SpecChain.SRIOVNetwork.InterfaceName != "eno50" {
		t.Errorf("unexpected sriov-network specChain: %+v", netDev.SpecChain)
	}

	md := common.FormatMarkdown(report)
	for _, needle := range []string{"### Host Devices & Passthrough Chains", "node1-000008000", "node1-000008004", "node1-000008005", "node1-eno50"} {
		if !strings.Contains(md, needle) {
			t.Errorf("expected markdown to contain %q", needle)
		}
	}
}

func TestRunVMInspector_HostDevicesBrokenChainsAndUSBOrphaned(t *testing.T) {
	exec := &common.MockExecutor{
		Responses: map[string]common.MockResponse{
			"kubectl get virtualmachine.kubevirt.io broken-dev-vm -n default -o json": {
				Stdout: `{
					"metadata": {"name": "broken-dev-vm", "namespace": "default"},
					"spec": {
						"runStrategy": "Always",
						"template": {
							"spec": {
								"domain": {
									"devices": {
										"hostDevices": [
											{"name": "node1-pci-1", "deviceName": "vendor.com/UNPERMITTED"},
											{"name": "node1-usb-1", "deviceName": "usb.com/cam"}
										]
									}
								},
								"volumes": [],
								"networks": []
							}
						}
					},
					"status": {"printableStatus": "Starting", "ready": false}
				}`,
			},
			"kubectl get virtualmachineinstance.kubevirt.io broken-dev-vm -n default -o json": {
				Stdout: `{"status": {"phase": "Scheduling"}}`,
			},
			"kubectl get kubevirt.kubevirt.io kubevirt -n harvester-system -o json": {
				Stdout: `{"spec": {"configuration": {"permittedHostDevices": {"pciHostDevices": [], "usb": [{"resourceName": "usb.com/cam"}]}}}}`,
			},
			"kubectl get pods -n default -l harvesterhci.io/vmName=broken-dev-vm -o json":        {Stdout: `{"items": []}`},
			"kubectl get pods -n default -l vm.kubevirt.io/name=broken-dev-vm -o json":           {Stdout: `{"items": []}`},
			"kubectl get virtualmachineinstancemigrations.kubevirt.io -n default -o json":        {Stdout: `{"items": []}`},
			"kubectl get pvc -n default -o json":                                                 {Stdout: `{"items": []}`},
			"kubectl get storageclass -o json":                                                   {Stdout: `{"items": []}`},
			"kubectl get virtualmachineimages.harvesterhci.io -A -o json":                        {Stdout: `{"items": []}`},
			"kubectl get volumes.longhorn.io -n longhorn-system -o json":                         {Stdout: `{"items": []}`},
			"kubectl get replicas.longhorn.io -n longhorn-system -o json":                        {Stdout: `{"items": []}`},
			"kubectl get network-attachment-definitions.k8s.cni.cncf.io -A -o json":              {Stdout: `{"items": []}`},
			"kubectl get events -n default -o json":                                              {Stdout: `{"items": []}`},
			"kubectl get sriovgpudevices.devices.harvesterhci.io -o json":                        {Stdout: `{"items": []}`},
			"kubectl get vgpudevices.devices.harvesterhci.io -o json":                            {Stdout: `{"items": []}`},
			"kubectl get sriovnetworkdevices.devices.harvesterhci.io -o json":                    {Stdout: `{"items": []}`},
			"kubectl get pcidevices.devices.harvesterhci.io -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node1-pci-1"}, "status": {"address": "0000:01:00.0", "nodeName": "node1"}}]}`,
			},
			"kubectl get pcideviceclaims.devices.harvesterhci.io -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node1-pci-1"}, "spec": {"nodeName": "node1"}, "status": {"passthroughEnabled": false}}]}`,
			},
			"kubectl get usbdevices.devices.harvesterhci.io -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node1-usb-1"}, "status": {"vendorID": "046d", "productID": "0825", "nodeName": "node1", "enabled": false, "status": "orphaned"}}]}`,
			},
			"kubectl get usbdeviceclaims.devices.harvesterhci.io -o json": {
				Stdout: `{"items": [{"metadata": {"name": "node1-usb-1"}, "spec": {"userName": "admin"}}]}`,
			},
		},
	}

	report, err := RunVMInspector(exec, model.Version{ID: "v1", Type: model.VersionTypeSupportBundle}, "ws", "default", "broken-dev-vm")
	if err != nil {
		t.Fatalf("RunVMInspector failed: %v", err)
	}
	if report.Status != common.HealthStatusCritical {
		t.Fatalf("expected critical status, got %q", report.Status)
	}

	var titles []string
	for _, f := range report.Findings {
		if f.Category == "device" {
			titles = append(titles, f.Title)
		}
	}
	joined := strings.Join(titles, " | ")
	for _, want := range []string{"not permitted in KubeVirt", "passthrough is not enabled", "USBDevice node1-usb-1 is orphaned"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected device finding containing %q, got: %s", want, joined)
		}
	}
}



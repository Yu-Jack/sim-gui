import { httpClient } from '../http';
import { buildDiagnosticApiUrl, fetchDiagnostic, fetchDiagnosticMarkdown } from './types';
import type { NodeSchedulingResult, SchedulingMismatch } from './types';

export interface VMCondition {
  type: string;
  status: string;
  reason?: string;
  message?: string;
}

export interface VMSummaryInfo {
  name: string;
  namespace: string;
  runStrategy?: string;
  running?: boolean;
  evictionStrategy?: string;
  printableStatus: string;
  ready: boolean;
  cpuCores?: number;
  memory?: string;
  nodeSelector?: Record<string, string>;
  conditions: VMCondition[];
}

export interface KubeVirtConfigInfo {
  cpuModel?: string;
  allowAutoConverge?: boolean;
  allowPostCopy?: boolean;
}

export interface VMIInterfaceInfo {
  name: string;
  interfaceName?: string;
  ipAddress?: string;
  mac?: string;
}

export interface VMIMigrationStateInfo {
  sourceNode?: string;
  targetNode?: string;
  completed: boolean;
  failed: boolean;
  endTimestamp?: string;
}

export interface VMISummaryInfo {
  exists: boolean;
  phase?: string;
  nodeName?: string;
  guestOS?: string;
  interfaces: VMIInterfaceInfo[];
  migrationState?: VMIMigrationStateInfo;
  conditions: VMCondition[];
}

export interface VMPodInfo {
  name: string;
  phase: string;
  readyCount: string;
  reason?: string;
  restarts: number;
  nodeName?: string;
  podIP?: string;
  creationTimestamp?: string;
}

export interface VMMigrationInfo {
  name: string;
  phase: string;
  creationTimestamp?: string;
  sourceNode?: string;
  targetNode?: string;
  sourcePod?: string;
  targetPod?: string;
  completed: boolean;
  failed: boolean;
  failureReason?: string;
}

export interface VMImageInfo {
  namespace?: string;
  name?: string;
  displayName?: string;
  backend?: string;
  progress?: number;
  imported: boolean;
  backingImage?: string;
  size?: number;
  virtualSize?: number;
}

export interface VMVolumeReplicaInfo {
  name: string;
  nodeID?: string;
  desireState?: string;
  currentState: string;
  instanceManagerName?: string;
  diskPath?: string;
  dataDirectoryName?: string;
  dataPath?: string;
  failedAt?: string;
}

export interface VMVolumeChain {
  diskName: string;
  sourceType: string;
  pvcName?: string;
  pvcPhase?: string;
  storageClass?: string;
  isThirdPartyCSI?: boolean;
  vmImage?: VMImageInfo;
  capacity?: string;
  pvName?: string;
  longhornVolumeName?: string;
  longhornState?: string;
  longhornRobustness?: string;
  currentNodeID?: string;
  numberOfReplicas?: number;
  accessMode?: string;
  dataEngine?: string;
  dataLocality?: string;
  migratable?: boolean;
  encrypted?: boolean;
  actualSize?: number;
  backingImage?: string;
  frontend?: string;
  engineImage?: string;
  replicas?: VMVolumeReplicaInfo[];
}

export interface VMNetworkInfo {
  name: string;
  type: string;
  multusNetworkName?: string;
  nadExists?: boolean;
  nadStatus?: 'found' | 'missing' | 'not_collected';
  bridge?: string;
  vlanID?: number;
  mac?: string;
  ipAddress?: string;
}

export interface VMDeviceSRIOVGPUInfo {
  name: string;
  nodeName?: string;
  address?: string;
  enabled: boolean;
  vfCount?: number;
  vgpuCount?: number;
  missing?: boolean;
}

export interface VMDeviceSRIOVNetworkInfo {
  name: string;
  nodeName?: string;
  address?: string;
  interfaceName?: string;
  numVFs: number;
  vfCount?: number;
  status?: string;
  missing?: boolean;
}

export interface VMDeviceVGPUInfo {
  name: string;
  nodeName?: string;
  address?: string;
  parentGPUDeviceAddress?: string;
  vgpuTypeName?: string;
  configuredVGPUTypeName?: string;
  enabled: boolean;
  vgpuStatus?: string;
  uuid?: string;
  missing?: boolean;
}

export interface VMDevicePCIInfo {
  name: string;
  nodeName?: string;
  address?: string;
  vendorID?: string;
  deviceID?: string;
  classID?: string;
  iommuGroup?: string;
  resourceName?: string;
  overrideResourceName?: string;
  kernelDriverInUse?: string;
  description?: string;
  missing?: boolean;
}

export interface VMDevicePCIClaimInfo {
  name: string;
  nodeName?: string;
  address?: string;
  userName?: string;
  disableResourcePooling?: boolean;
  skipVFIOBinding?: boolean;
  overrideResourceName?: string;
  kernelDriverToUnbind?: string;
  passthroughEnabled: boolean;
  ownerKinds?: string[];
  missing?: boolean;
}

export interface VMDeviceUSBInfo {
  name: string;
  nodeName?: string;
  vendorID?: string;
  productID?: string;
  devicePath?: string;
  pciAddress?: string;
  resourceName?: string;
  description?: string;
  classType?: string;
  enabled: boolean;
  status?: string;
  message?: string;
  missing?: boolean;
}

export interface VMDeviceUSBClaimInfo {
  name: string;
  userName?: string;
  nodeName?: string;
  pciAddress?: string;
  missing?: boolean;
}

export type VMDeviceChainKind =
  | 'sriov-vgpu'
  | 'sriov-network'
  | 'pci'
  | 'usb'
  | 'legacy-vgpu'
  | 'unknown';

export interface VMDeviceChainNode {
  name: string;
  kind: VMDeviceChainKind;
  sriovGPU?: VMDeviceSRIOVGPUInfo;
  sriovNetwork?: VMDeviceSRIOVNetworkInfo;
  vgpu?: VMDeviceVGPUInfo;
  pciDevice?: VMDevicePCIInfo;
  pciDeviceClaim?: VMDevicePCIClaimInfo;
  usbDevice?: VMDeviceUSBInfo;
  usbDeviceClaim?: VMDeviceUSBClaimInfo;
}

export interface VMHostDeviceChain {
  specType: 'hostDevice' | 'gpu' | string;
  specName: string;
  deviceName: string;
  permittedInKubeVirt?: boolean;
  permittedVendorSelector?: string;
  externalResourceProvider?: boolean;
  specChain?: VMDeviceChainNode;
  allocatedDevices?: string[];
  allocatedChains?: VMDeviceChainNode[];
  allocationMatchesSpec?: boolean;
}

export interface VMEventInfo {
  type: string;
  reason: string;
  involvedKind: string;
  involvedName: string;
  message: string;
  count: number;
  lastTimestamp: string;
}

export interface VMInspectorData {
  vm: VMSummaryInfo;
  vmi: VMISummaryInfo;
  kubeVirtConfig?: KubeVirtConfigInfo;
  pods: VMPodInfo[];
  migrations: VMMigrationInfo[];
  volumes: VMVolumeChain[];
  networks: VMNetworkInfo[];
  hostDevices?: VMHostDeviceChain[];
  scheduling?: VMPodScheduling[];
  events: VMEventInfo[];
}

/** Why an unscheduled virt-launcher pod cannot be placed on each node. */
export interface VMPodScheduling {
  podName: string;
  nodes: NodeSchedulingResult[];
  blockingOnAllNodes?: SchedulingMismatch[];
}

export interface VMInventory {
  namespaces: string[];
  vmsByNamespace: Record<string, string[]>;
  totalMigrations?: number;
}

export const getDiagnosticsVMInventory = async (workspaceName: string, versionID: string) => {
  const response = await httpClient.get<VMInventory>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/vms`
  );
  return response.data;
};

export const getDiagnosticsMigrationVMInventory = async (workspaceName: string, versionID: string) => {
  const response = await httpClient.get<VMInventory>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/migration-vms`
  );
  return response.data;
};

export const getDiagnosticsVM = (
  workspaceName: string,
  versionID: string,
  namespace: string,
  vmName: string
) => fetchDiagnostic<VMInspectorData>(workspaceName, versionID, 'vm', { namespace, vmName });

export const getDiagnosticsVMMarkdown = (
  workspaceName: string,
  versionID: string,
  namespace: string,
  vmName: string
) => fetchDiagnosticMarkdown(workspaceName, versionID, 'vm', { namespace, vmName });

export const getDiagnosticsVMApiUrl = (
  workspaceName: string,
  versionID: string,
  namespace: string,
  vmName: string,
  format: 'json' | 'markdown' = 'markdown'
) => buildDiagnosticApiUrl(workspaceName, versionID, 'vm', { namespace, vmName }, format);

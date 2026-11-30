import axios from 'axios';
import type { Workspace, UpdateStatus } from '../types';

const client = axios.create({
  baseURL: 'http://localhost:8080/api',
});

export const getWorkspaces = async () => {
  const response = await client.get<Workspace[]>('/workspaces');
  return response.data;
};

export const createWorkspace = async (name: string) => {
  const response = await client.post<Workspace>('/workspaces', { name });
  return response.data;
};

export const renameWorkspace = async (oldName: string, newName: string) => {
  await client.put(`/workspaces/${oldName}`, { name: newName });
};

export const deleteWorkspace = async (name: string) => {
  await client.delete(`/workspaces/${name}`);
};

export const getWorkspace = async (name: string) => {
  const response = await client.get<Workspace>(`/workspaces/${name}`);
  return response.data;
};

export const uploadVersion = async (workspaceName: string, files: File | File[]) => {
  const formData = new FormData();
  const fileList = Array.isArray(files) ? files : [files];
  
  fileList.forEach(file => {
    formData.append('file', file);
  });

  await client.post(`/workspaces/${workspaceName}/versions`, formData, {
    headers: {
      'Content-Type': 'multipart/form-data',
    },
  });
};

export const startSimulator = async (workspaceName: string, versionID: string) => {
  await client.post(`/workspaces/${workspaceName}/versions/${versionID}/start`);
};

export const stopSimulator = async (workspaceName: string, versionID: string) => {
  await client.post(`/workspaces/${workspaceName}/versions/${versionID}/stop`);
};

export const getSimulatorStatus = async (workspaceName: string, versionID: string) => {
  const response = await client.get<{ running: boolean; ready: boolean }>(`/workspaces/${workspaceName}/versions/${versionID}/status`);
  return response.data;
};

export const getKubeconfigUrl = (workspaceName: string, versionID: string) => {
  return `/api/workspaces/${workspaceName}/versions/${versionID}/kubeconfig`;
};

export const getWorkspaceKubeconfigUrl = (workspaceName: string) => {
  return `/api/workspaces/${workspaceName}/kubeconfig`;
};

export const deleteVersion = async (workspaceName: string, versionID: string) => {
  await client.delete(`/workspaces/${workspaceName}/versions/${versionID}`);
};

export const cleanVersionImage = async (workspaceName: string, versionID: string) => {
  await client.post(`/workspaces/${workspaceName}/versions/${versionID}/clean-image`);
};

export const cleanAllWorkspaceImages = async (workspaceName: string) => {
  await client.post(`/workspaces/${workspaceName}/clean-all`);
};

export const cleanAllImages = async () => {
  await client.post('/clean-all');
};

export interface ResourceHistoryResult {
  versionID: string;
  content: string;
  error?: string;
  status: 'found' | 'not_found' | 'stopped' | 'error';
}

export const getResourceHistory = async (workspaceName: string, resource: string) => {
  const response = await client.post<ResourceHistoryResult[]>(`/workspaces/${workspaceName}/resource-history`, { resource });
  return response.data;
};

export const getNamespaces = async (workspaceName: string, versionID?: string) => {
  const response = await client.get<string[]>(`/workspaces/${workspaceName}/namespaces`, {
    params: { version: versionID }
  });
  return response.data;
};

export const getResourceTypes = async (workspaceName: string) => {
  const response = await client.get<string[]>(`/workspaces/${workspaceName}/resource-types`);
  return response.data;
};

export const getResources = async (workspaceName: string, namespace: string, resourceType: string, keyword: string, versionID?: string) => {
  const response = await client.get<string[]>(`/workspaces/${workspaceName}/resources`, {
    params: { namespace, resourceType, keyword, version: versionID }
  });
  return response.data;
};

export const startCodeServer = async (workspaceName: string, versionID: string) => {
  const response = await client.post<{ url: string }>(`/workspaces/${workspaceName}/versions/${versionID}/code-server`);
  return response.data;
};

export const getUpdateStatus = async () => {
  const response = await client.get<UpdateStatus>('/update-status');
  return response.data;
};

export interface NodeCompatibilityResult {
  nodeName: string;
  matches: boolean;
  missingLabels: Array<{ key: string; value: string }>;
}

export interface NodeToNodeCompatibility {
  sourceNode: string;
  targetNode: string;
  missingLabels: Array<{ key: string; value: string }>;
}

export interface PodInfo {
  name: string;
  creationTime: string;
}

export interface MigrationInfo {
  name: string;
  creationTime: string;
  sourcePod: string;
  targetPod: string;
  yaml: string;
}

export interface VirtualMachinePodsResult {
  vmName: string;
  pods: PodInfo[];
  migrations: MigrationInfo[];
  error?: string;
}

export interface LiveMigrationCheckResult {
  podName: string;
  nodeSelector?: Record<string, string>;
  nodeResults: NodeCompatibilityResult[];
  nodeToNodeCompatibilities?: NodeToNodeCompatibility[];
  error?: string;
}

export const getVirtualMachinePods = async (workspaceName: string, versionID: string, namespace: string, vmName: string) => {
  const response = await client.post<VirtualMachinePodsResult>(`/workspaces/${workspaceName}/vm-pods`, {
    versionID,
    namespace,
    vmName
  });
  return response.data;
};

export const checkLiveMigration = async (workspaceName: string, versionID: string, namespace: string, podName: string) => {
  const response = await client.post<LiveMigrationCheckResult>(`/workspaces/${workspaceName}/live-migration-check`, { 
    versionID,
    namespace, 
    podName 
  });
  return response.data;
};

export type DiagnosticSeverity = 'critical' | 'warning' | 'info';
export type HealthStatus = 'healthy' | 'degraded' | 'critical' | 'unknown';

export interface DiagnosticFinding {
  severity: DiagnosticSeverity;
  category: string;
  resource?: string;
  title: string;
  message: string;
  suggestion?: string;
}

export interface FindingCounts {
  critical: number;
  warning: number;
  info: number;
}

export interface BundleMetadata {
  bundleName?: string;
  bundleVersion?: string;
  kubernetesVersion?: string;
  projectNamespaceUUID?: string;
  bundleCreatedAt?: string;
  issueURL?: string;
  issueDescription?: string;
}

export interface BundleContext {
  versionType: string;
  extractedDir?: string;
  hasExtractedFiles: boolean;
  hasNodeLogs: boolean;
  hasPodLogs: boolean;
  metadata?: BundleMetadata;
  collectedNamespaces?: string[];
  uncollectedNamespaces?: string[];
  bundleErrorCount?: number;
  actionableErrorLogs?: string[];
}

export interface OverviewSummary {
  nodesTotal: number;
  nodesReady: number;
  nodesNotReady: number;
  nodesUnschedulable: number;
  podsTotal: number;
  podsUnhealthy: number;
  volumesTotal: number;
  volumesHealthy: number;
  volumesDegraded: number;
  volumesFaulted: number;
  volumesDetached: number;
  vmsTotal: number;
  vmsRunning: number;
  vmsStopped: number;
  vmsAbnormal: number;
  upgradesTotal: number;
  warningEventsTotal: number;
}

export interface NodeOverview {
  name: string;
  ready: boolean;
  unschedulable: boolean;
  roles: string[];
  kubeletVersion: string;
  osImage: string;
  pressures: string[];
  taints: string[];
  readyMessage?: string;
}

export interface UnhealthyPod {
  namespace: string;
  name: string;
  phase: string;
  reason: string;
  restarts: number;
  nodeName: string;
  readyCount: string;
}

export interface UnhealthyVolume {
  name: string;
  state: string;
  robustness: string;
  nodeID: string;
  pvcName?: string;
  pvcNamespace?: string;
  size?: string;
}

export interface AbnormalVM {
  namespace: string;
  name: string;
  printableStatus: string;
  ready: boolean;
  reason?: string;
}

export interface UpgradeOverview {
  namespace: string;
  name: string;
  version: string;
  state: string;
  completed: boolean;
  failed: boolean;
  message?: string;
}

export interface WarningEventOverview {
  namespace: string;
  reason: string;
  involvedKind: string;
  involvedName: string;
  message: string;
  count: number;
  lastTimestamp: string;
}

export interface OverviewData {
  harvesterVersion?: string;
  kubernetesVersion?: string;
  summary: OverviewSummary;
  nodes: NodeOverview[];
  unhealthyPods: UnhealthyPod[];
  unhealthyVolumes: UnhealthyVolume[];
  abnormalVMs: AbnormalVM[];
  upgrades: UpgradeOverview[];
  recentWarningEvents: WarningEventOverview[];
}

export interface DiagnosticReport<T = unknown> {
  module: string;
  workspace: string;
  versionID: string;
  generatedAt: string;
  status: HealthStatus;
  summary: string;
  counts: FindingCounts;
  findings: DiagnosticFinding[];
  bundleContext?: BundleContext;
  data?: T;
  warnings?: string[];
}

export const getDiagnosticsOverview = async (workspaceName: string, versionID: string) => {
  const response = await client.get<DiagnosticReport<OverviewData>>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/overview`
  );
  return response.data;
};

export const getDiagnosticsOverviewMarkdown = async (workspaceName: string, versionID: string) => {
  const response = await client.get<string>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/overview`,
    { params: { format: 'markdown' }, responseType: 'text' }
  );
  return response.data;
};

export const getDiagnosticsOverviewApiUrl = (workspaceName: string, versionID: string, format: 'json' | 'markdown' = 'markdown') => {
  return `http://localhost:8080/api/workspaces/${workspaceName}/versions/${versionID}/diagnostics/overview?format=${format}`;
};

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

export interface VMVolumeChain {
  diskName: string;
  sourceType: string;
  pvcName?: string;
  pvcPhase?: string;
  storageClass?: string;
  isThirdPartyCSI?: boolean;
  capacity?: string;
  pvName?: string;
  longhornVolumeName?: string;
  longhornState?: string;
  longhornRobustness?: string;
  currentNodeID?: string;
  numberOfReplicas?: number;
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
  events: VMEventInfo[];
}

export interface VMInventory {
  namespaces: string[];
  vmsByNamespace: Record<string, string[]>;
  totalMigrations?: number;
}

export const getDiagnosticsVMInventory = async (workspaceName: string, versionID: string) => {
  const response = await client.get<VMInventory>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/vms`
  );
  return response.data;
};

export const getDiagnosticsMigrationVMInventory = async (workspaceName: string, versionID: string) => {
  const response = await client.get<VMInventory>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/migration-vms`
  );
  return response.data;
};

export const getDiagnosticsVM = async (
  workspaceName: string,
  versionID: string,
  namespace: string,
  vmName: string
) => {
  const response = await client.get<DiagnosticReport<VMInspectorData>>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/vm`,
    { params: { namespace, vmName } }
  );
  return response.data;
};

export const getDiagnosticsVMMarkdown = async (
  workspaceName: string,
  versionID: string,
  namespace: string,
  vmName: string
) => {
  const response = await client.get<string>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/vm`,
    { params: { namespace, vmName, format: 'markdown' }, responseType: 'text' }
  );
  return response.data;
};

export const getDiagnosticsVMApiUrl = (
  workspaceName: string,
  versionID: string,
  namespace: string,
  vmName: string,
  format: 'json' | 'markdown' = 'markdown'
) => {
  const params = new URLSearchParams({ namespace, vmName, format });
  return `http://localhost:8080/api/workspaces/${workspaceName}/versions/${versionID}/diagnostics/vm?${params.toString()}`;
};

export interface StorageSummary {
  longhornNodesTotal: number;
  longhornNodesReady: number;
  disksTotal: number;
  disksUnhealthy: number;
  volumesTotal: number;
  volumesHealthy: number;
  volumesDegraded: number;
  volumesFaulted: number;
  volumesDetached: number;
  replicasTotal: number;
  replicasFailed: number;
  pvcsTotal: number;
  pvcsUnbound: number;
  pvsFailed: number;
}

export interface LonghornDiskInfo {
  nodeName: string;
  diskName: string;
  path: string;
  allowScheduling: boolean;
  ready: boolean;
  schedulable: boolean;
  storageMaximum: number;
  storageAvailable: number;
  storageScheduled: number;
  usedPercent: number;
  message?: string;
}

export interface LonghornNodeInfo {
  name: string;
  allowScheduling: boolean;
  ready: boolean;
  schedulable: boolean;
  readyMessage?: string;
  disks: LonghornDiskInfo[];
}

export interface StorageVolumeInfo {
  name: string;
  state: string;
  robustness: string;
  currentNodeID?: string;
  numberOfReplicas: number;
  expectedSCReplicas?: number;
  runningReplicas: number;
  failedReplicas: number;
  size?: string;
  pvcNamespace?: string;
  pvcName?: string;
  pvName?: string;
}

export interface FailedReplicaInfo {
  name: string;
  volumeName: string;
  nodeID?: string;
  diskID?: string;
  desireState?: string;
  currentState: string;
  instanceManagerName?: string;
  failedAt?: string;
}

export interface UnboundPVCInfo {
  namespace: string;
  name: string;
  phase: string;
  storageClass?: string;
  volumeName?: string;
}

export interface StorageDiagnosticsData {
  summary: StorageSummary;
  nodes: LonghornNodeInfo[];
  volumes: StorageVolumeInfo[];
  failedReplicas: FailedReplicaInfo[];
  unboundPVCs: UnboundPVCInfo[];
}

export const getDiagnosticsStorage = async (workspaceName: string, versionID: string) => {
  const response = await client.get<DiagnosticReport<StorageDiagnosticsData>>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/storage`
  );
  return response.data;
};

export const getDiagnosticsStorageMarkdown = async (workspaceName: string, versionID: string) => {
  const response = await client.get<string>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/storage`,
    { params: { format: 'markdown' }, responseType: 'text' }
  );
  return response.data;
};

export const getDiagnosticsStorageApiUrl = (
  workspaceName: string,
  versionID: string,
  format: 'json' | 'markdown' = 'markdown'
) => {
  return `http://localhost:8080/api/workspaces/${workspaceName}/versions/${versionID}/diagnostics/storage?format=${format}`;
};

export interface UpgradeCondition {
  type: string;
  status: string;
  reason?: string;
  message?: string;
}

export interface UpgradeNodeStatus {
  nodeName: string;
  state: string;
  reason?: string;
  message?: string;
}

export interface UpgradeDetail {
  namespace: string;
  name: string;
  targetVersion: string;
  previousVersion?: string;
  state: string;
  completed: boolean;
  failed: boolean;
  creationTime?: string;
  conditions: UpgradeCondition[];
  nodeStatuses: UpgradeNodeStatus[];
}

export interface UpgradePlanInfo {
  name: string;
  version?: string;
  latestHash?: string;
  applying?: string[];
}

export interface UpgradeJobInfo {
  namespace: string;
  name: string;
  active: number;
  succeeded: number;
  failed: number;
  status: string;
}

export interface NonReadyResourceInfo {
  kind: string;
  namespace?: string;
  name: string;
  message?: string;
}

export interface ManagedChartInfo {
  name: string;
  ready: boolean;
  readyCount: number;
  desiredReady: number;
  nonReadyResources: NonReadyResourceInfo[];
  message?: string;
}

export interface UpgradeV2PlanInfo {
  namespace: string;
  name: string;
  version?: string;
  currentPhase?: string;
  conditions: UpgradeCondition[];
}

export interface UpgradeSummary {
  upgradesTotal: number;
  upgradesFailed: number;
  upgradesActive: number;
  upgradeV2PlansTotal: number;
  managedChartsTotal: number;
  managedChartsNotReady: number;
  plansTotal: number;
  jobsTotal: number;
  jobsFailed: number;
  logFilesFound: number;
}

export interface UpgradeDiagnosticsData {
  summary: UpgradeSummary;
  upgrades: UpgradeDetail[];
  upgradeV2Plans: UpgradeV2PlanInfo[];
  managedCharts: ManagedChartInfo[];
  plans: UpgradePlanInfo[];
  jobs: UpgradeJobInfo[];
  upgradeLogFiles?: string[];
}

export const getDiagnosticsUpgrade = async (workspaceName: string, versionID: string) => {
  const response = await client.get<DiagnosticReport<UpgradeDiagnosticsData>>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/upgrade`
  );
  return response.data;
};

export const getDiagnosticsUpgradeMarkdown = async (workspaceName: string, versionID: string) => {
  const response = await client.get<string>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/upgrade`,
    { params: { format: 'markdown' }, responseType: 'text' }
  );
  return response.data;
};

export const getDiagnosticsUpgradeApiUrl = (
  workspaceName: string,
  versionID: string,
  format: 'json' | 'markdown' = 'markdown'
) => {
  return `http://localhost:8080/api/workspaces/${workspaceName}/versions/${versionID}/diagnostics/upgrade?format=${format}`;
};

export interface NetworkSummary {
  nodesTotal: number;
  clusterNetworksTotal: number;
  vlanConfigsTotal: number;
  vlanStatusesTotal: number;
  vlanStatusesNotReady: number;
  nadsTotal: number;
  nadsInvalid: number;
}

export interface ClusterNetworkInfo {
  name: string;
  ready: boolean;
  message?: string;
  description?: string;
}

export interface VlanConfigInfo {
  name: string;
  clusterNetwork: string;
  nodeSelector?: Record<string, string>;
  uplinkNICs?: string[];
  bondMode?: string;
  mtu?: number;
  applied: boolean;
  message?: string;
}

export interface VlanStatusInfo {
  name: string;
  node: string;
  clusterNetwork: string;
  vlanConfig?: string;
  ready: boolean;
  message?: string;
}

export interface NADInfo {
  namespace: string;
  name: string;
  clusterNetwork?: string;
  cniType?: string;
  bridge?: string;
  vlanID?: number;
  validConfig: boolean;
}

export interface NetworkDiagnosticsData {
  summary: NetworkSummary;
  clusterNetworks: ClusterNetworkInfo[];
  vlanConfigs: VlanConfigInfo[];
  vlanStatuses: VlanStatusInfo[];
  nads: NADInfo[];
}

export const getDiagnosticsNetwork = async (workspaceName: string, versionID: string) => {
  const response = await client.get<DiagnosticReport<NetworkDiagnosticsData>>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/network`
  );
  return response.data;
};

export const getDiagnosticsNetworkMarkdown = async (workspaceName: string, versionID: string) => {
  const response = await client.get<string>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/network`,
    { params: { format: 'markdown' }, responseType: 'text' }
  );
  return response.data;
};

export const getDiagnosticsNetworkApiUrl = (
  workspaceName: string,
  versionID: string,
  format: 'json' | 'markdown' = 'markdown'
) => {
  return `http://localhost:8080/api/workspaces/${workspaceName}/versions/${versionID}/diagnostics/network?format=${format}`;
};

export interface DrainNodeStatus {
  name: string;
  ready: boolean;
  unschedulable: boolean;
  drainRequested: boolean;
  drainForced: boolean;
  maintainStatus?: string;
  activePods: number;
}

export interface DrainBlockingPod {
  namespace: string;
  name: string;
  nodeName: string;
  ownerKind?: string;
  phase: string;
}

export interface LastReplicaBlocker {
  nodeName: string;
  vmNamespace: string;
  vmName: string;
  pvcName: string;
  longhornVolume: string;
  healthyCount: number;
}

export interface BlockingPDB {
  namespace: string;
  name: string;
  currentHealthy: number;
  desiredHealthy: number;
  expectedPods: number;
  disruptionsAllowed: number;
}

export interface StuckMigrationInfo {
  namespace: string;
  name: string;
  vmiName: string;
  phase: string;
  sourceNode?: string;
  targetNode?: string;
}

export interface DrainSummary {
  nodesDrainingOrCordoned: number;
  lastReplicaBlockers: number;
  blockingPDBs: number;
  stuckMigrations: number;
  unevictedPods: number;
}

export interface DrainDiagnosticsData {
  targetNode?: string;
  kubeVirtCPUModel?: string;
  summary: DrainSummary;
  nodes: DrainNodeStatus[];
  lastReplicaBlockers: LastReplicaBlocker[];
  blockingPDBs: BlockingPDB[];
  stuckMigrations: StuckMigrationInfo[];
  unevictedPods: DrainBlockingPod[];
}

export const getDiagnosticsDrain = async (workspaceName: string, versionID: string, node?: string) => {
  const response = await client.get<DiagnosticReport<DrainDiagnosticsData>>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/drain`,
    { params: node ? { node } : undefined }
  );
  return response.data;
};

export const getDiagnosticsDrainMarkdown = async (workspaceName: string, versionID: string, node?: string) => {
  const response = await client.get<string>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/drain`,
    { params: { format: 'markdown', ...(node ? { node } : {}) }, responseType: 'text' }
  );
  return response.data;
};

export const getDiagnosticsDrainApiUrl = (
  workspaceName: string,
  versionID: string,
  node?: string,
  format: 'json' | 'markdown' = 'markdown'
) => {
  const params = new URLSearchParams({ format });
  if (node) params.set('node', node);
  return `http://localhost:8080/api/workspaces/${workspaceName}/versions/${versionID}/diagnostics/drain?${params.toString()}`;
};

export interface LogLineMatch {
  lineNumber: number;
  text: string;
}

export interface LogFileMatch {
  source: string;
  nodeOrNamespace: string;
  fileName: string;
  relativePath: string;
  totalMatches: number;
  lines: LogLineMatch[];
}

export interface LogScanSummary {
  filesScanned: number;
  filesMatched: number;
  totalMatches: number;
}

export interface LogScannerData {
  extracted: boolean;
  scope: string;
  query?: string;
  nodeFilter?: string;
  availableNodes: string[];
  summary: LogScanSummary;
  matches: LogFileMatch[];
}

export interface LogScanParams {
  query?: string;
  scope?: 'nodes' | 'pods' | 'all';
  node?: string;
  maxPerFile?: number;
}

export const getDiagnosticsLogs = async (
  workspaceName: string,
  versionID: string,
  params?: LogScanParams
) => {
  const response = await client.get<DiagnosticReport<LogScannerData>>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/logs`,
    { params }
  );
  return response.data;
};

export const getDiagnosticsLogsMarkdown = async (
  workspaceName: string,
  versionID: string,
  params?: LogScanParams
) => {
  const response = await client.get<string>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/logs`,
    { params: { ...params, format: 'markdown' }, responseType: 'text' }
  );
  return response.data;
};

export const getDiagnosticsLogsApiUrl = (
  workspaceName: string,
  versionID: string,
  params?: LogScanParams,
  format: 'json' | 'markdown' = 'markdown'
) => {
  const sp = new URLSearchParams({ format });
  if (params?.query) sp.set('query', params.query);
  if (params?.scope) sp.set('scope', params.scope);
  if (params?.node) sp.set('node', params.node);
  if (params?.maxPerFile) sp.set('maxPerFile', String(params.maxPerFile));
  return `http://localhost:8080/api/workspaces/${workspaceName}/versions/${versionID}/diagnostics/logs?${sp.toString()}`;
};

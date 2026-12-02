import { buildDiagnosticApiUrl, fetchDiagnostic, fetchDiagnosticMarkdown } from './types';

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
  vmNamespace?: string;
  vmName?: string;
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

export const getDiagnosticsStorage = (workspaceName: string, versionID: string) =>
  fetchDiagnostic<StorageDiagnosticsData>(workspaceName, versionID, 'storage');

export const getDiagnosticsStorageMarkdown = (workspaceName: string, versionID: string) =>
  fetchDiagnosticMarkdown(workspaceName, versionID, 'storage');

export const getDiagnosticsStorageApiUrl = (
  workspaceName: string,
  versionID: string,
  format: 'json' | 'markdown' = 'markdown'
) => buildDiagnosticApiUrl(workspaceName, versionID, 'storage', undefined, format);

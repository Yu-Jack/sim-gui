import { buildDiagnosticApiUrl, fetchDiagnostic, fetchDiagnosticMarkdown } from './types';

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
  onTargetNode: boolean;
}

export interface BlockingPDB {
  namespace: string;
  name: string;
  currentHealthy: number;
  desiredHealthy: number;
  expectedPods: number;
  disruptionsAllowed: number;
  matchingNodes: string[];
  targetNodes: string[];
}

export interface DrainCheckStatus {
  complete: boolean;
  reasons: string[];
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
  lastReplicaCheck: DrainCheckStatus;
  pdbCheck: DrainCheckStatus;
}

export const getDiagnosticsDrain = (workspaceName: string, versionID: string, node?: string) =>
  fetchDiagnostic<DrainDiagnosticsData>(workspaceName, versionID, 'drain', node ? { node } : undefined);

export const getDiagnosticsDrainMarkdown = (workspaceName: string, versionID: string, node?: string) =>
  fetchDiagnosticMarkdown(workspaceName, versionID, 'drain', node ? { node } : undefined);

export const getDiagnosticsDrainApiUrl = (
  workspaceName: string,
  versionID: string,
  node?: string,
  format: 'json' | 'markdown' = 'markdown'
) => buildDiagnosticApiUrl(workspaceName, versionID, 'drain', node ? { node } : undefined, format);

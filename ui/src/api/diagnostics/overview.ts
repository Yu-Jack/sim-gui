import { buildDiagnosticApiUrl, fetchDiagnostic, fetchDiagnosticMarkdown } from './types';
import { httpClient, workspaceApiPath } from '../http';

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
  vmsShouldBeRunning?: number;
  upgradesTotal: number;
  warningEventsTotal: number;
  simArtifactEvents: number;
}

export interface CPUModelCompatibility {
  model: string;
  isDefault: boolean;
  supportedNodes: string[];
  unsupportedNodes: string[];
  vms: number;
  vmNames: string[];
}

export interface UncollectedNamespaceImpact {
  namespace: string;
  pvcs: string[];
  mentionedInIssue?: boolean;
}

export interface NodeOverview {
  name: string;
  ready: boolean;
  unschedulable: boolean;
  roles: string[];
  kubeletVersion: string;
  osImage: string;
  kernelVersion?: string;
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
  lastRestartAt?: string;
  lastRestartReason?: string;
  lastRestartAge?: string;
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
  runStrategy?: string;
  shouldBeRunning?: boolean;
  notReadySince?: string;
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
  kubeVirtCPUModel?: string;
  cpuModels: CPUModelCompatibility[];
  uncollectedNamespaces?: UncollectedNamespaceImpact[];
}

export const getDiagnosticsOverview = (workspaceName: string, versionID: string) =>
  fetchDiagnostic<OverviewData>(workspaceName, versionID, 'overview');

export const getDiagnosticsOverviewMarkdown = (workspaceName: string, versionID: string) =>
  fetchDiagnosticMarkdown(workspaceName, versionID, 'overview');

export const getDiagnosticsOverviewApiUrl = (
  workspaceName: string,
  versionID: string,
  format: 'json' | 'markdown' = 'markdown'
) => buildDiagnosticApiUrl(workspaceName, versionID, 'overview', undefined, format);

const overviewComparisonPath = (workspaceName: string) =>
  workspaceApiPath(`/workspaces/${encodeURIComponent(workspaceName)}/diagnostics/overview/compare`);

const overviewComparisonParams = (versionIDs: string[], refresh: boolean) => {
  const params = new URLSearchParams();
  for (const versionID of versionIDs) {
    params.append('versionIDs', versionID);
  }
  if (refresh) params.set('refresh', 'true');
  return params;
};

export const getDiagnosticsOverviewComparisonMarkdown = async (
  workspaceName: string,
  versionIDs: string[],
  refresh = false
) => {
  const params = overviewComparisonParams(versionIDs, refresh);
  const response = await httpClient.get<string>(
    `${overviewComparisonPath(workspaceName)}?${params.toString()}`,
    { responseType: 'text' }
  );
  return response.data;
};

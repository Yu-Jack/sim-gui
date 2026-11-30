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

import { httpClient } from './http';
import type { NodeSchedulingResult, SchedulingMismatch } from './diagnostics/types';

export interface ResourceHistoryResult {
  versionID: string;
  content: string;
  error?: string;
  status: 'found' | 'not_found' | 'stopped' | 'error';
  /** metadata.labels of the found resource. */
  labels?: Record<string, string>;
}

export const getResourceHistory = async (workspaceName: string, resource: string) => {
  const response = await httpClient.post<ResourceHistoryResult[]>(
    `/workspaces/${workspaceName}/resource-history`,
    { resource }
  );
  return response.data;
};

export const getNamespaces = async (workspaceName: string, versionID?: string) => {
  const response = await httpClient.get<string[]>(`/workspaces/${workspaceName}/namespaces`, {
    params: { version: versionID },
  });
  return response.data;
};

export const getResourceTypes = async (workspaceName: string) => {
  const response = await httpClient.get<string[]>(`/workspaces/${workspaceName}/resource-types`);
  return response.data;
};

export const getResources = async (
  workspaceName: string,
  namespace: string,
  resourceType: string,
  keyword: string,
  versionID?: string
) => {
  const response = await httpClient.get<string[]>(`/workspaces/${workspaceName}/resources`, {
    params: { namespace, resourceType, keyword, version: versionID },
  });
  return response.data;
};

export interface ResourceYamlResponse {
  workspace: string;
  versionID: string;
  resourceType: string;
  name: string;
  namespace?: string;
  yaml: string;
}

export const getResourceYaml = async (
  workspaceName: string,
  versionID: string,
  resourceType: string,
  name: string,
  namespace?: string
) => {
  const params: Record<string, string> = { type: resourceType, name };
  if (namespace) {
    params.namespace = namespace;
  }
  const response = await httpClient.get<ResourceYamlResponse>(
    `/workspaces/${workspaceName}/versions/${versionID}/resource-yaml`,
    { params }
  );
  return response.data;
};

export interface NodeAffinitySelector {
  nodeSelectorTerms: Array<{
    matchExpressions?: Array<{ key: string; operator: string; values?: string[] }>;
    matchFields?: Array<{ key: string; operator: string; values?: string[] }>;
  }>;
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
  nodeAffinity?: NodeAffinitySelector;
  nodeResults: NodeSchedulingResult[];
  blockingOnAllNodes?: SchedulingMismatch[];
  nodeToNodeCompatibilities?: NodeToNodeCompatibility[];
  error?: string;
}

export const getVirtualMachinePods = async (
  workspaceName: string,
  versionID: string,
  namespace: string,
  vmName: string
) => {
  const response = await httpClient.post<VirtualMachinePodsResult>(
    `/workspaces/${workspaceName}/vm-pods`,
    { versionID, namespace, vmName }
  );
  return response.data;
};

export const checkLiveMigration = async (
  workspaceName: string,
  versionID: string,
  namespace: string,
  podName: string
) => {
  const response = await httpClient.post<LiveMigrationCheckResult>(
    `/workspaces/${workspaceName}/live-migration-check`,
    { versionID, namespace, podName }
  );
  return response.data;
};

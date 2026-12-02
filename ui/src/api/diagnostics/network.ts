import { buildDiagnosticApiUrl, fetchDiagnostic, fetchDiagnosticMarkdown } from './types';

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
  config?: string;
}

export interface NetworkDiagnosticsData {
  summary: NetworkSummary;
  clusterNetworks: ClusterNetworkInfo[];
  vlanConfigs: VlanConfigInfo[];
  vlanStatuses: VlanStatusInfo[];
  nads: NADInfo[];
}

export const getDiagnosticsNetwork = (workspaceName: string, versionID: string) =>
  fetchDiagnostic<NetworkDiagnosticsData>(workspaceName, versionID, 'network');

export const getDiagnosticsNetworkMarkdown = (workspaceName: string, versionID: string) =>
  fetchDiagnosticMarkdown(workspaceName, versionID, 'network');

export const getDiagnosticsNetworkApiUrl = (
  workspaceName: string,
  versionID: string,
  format: 'json' | 'markdown' = 'markdown'
) => buildDiagnosticApiUrl(workspaceName, versionID, 'network', undefined, format);

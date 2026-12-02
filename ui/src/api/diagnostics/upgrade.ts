import { buildDiagnosticApiUrl, fetchDiagnostic, fetchDiagnosticMarkdown } from './types';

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

export const getDiagnosticsUpgrade = (workspaceName: string, versionID: string) =>
  fetchDiagnostic<UpgradeDiagnosticsData>(workspaceName, versionID, 'upgrade');

export const getDiagnosticsUpgradeMarkdown = (workspaceName: string, versionID: string) =>
  fetchDiagnosticMarkdown(workspaceName, versionID, 'upgrade');

export const getDiagnosticsUpgradeApiUrl = (
  workspaceName: string,
  versionID: string,
  format: 'json' | 'markdown' = 'markdown'
) => buildDiagnosticApiUrl(workspaceName, versionID, 'upgrade', undefined, format);

import { API_BASE, getApiOrigin, httpClient, workspaceApiPath } from '../http';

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

export type SchedulingMismatchKind = 'nodeSelector' | 'nodeAffinity' | 'taint' | 'unschedulable';

/** One hard scheduling constraint a node fails for a pod (mirrors common.SchedulingMismatch). */
export interface SchedulingMismatch {
  kind: SchedulingMismatchKind;
  key?: string;
  operator?: string;
  values?: string[];
  effect?: string;
  actual?: string;
  missing?: boolean;
  term?: number;
}

export interface NodeSchedulingResult {
  nodeName: string;
  fits: boolean;
  mismatches?: SchedulingMismatch[];
  /** not-ready/unreachable taints skipped because the node reports Ready=True (simulator artifact). */
  ignoredTaints?: string[];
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

export const diagnosticPath = (workspaceName: string, versionID: string, module: string) =>
  workspaceApiPath(`/workspaces/${encodeURIComponent(workspaceName)}/versions/${encodeURIComponent(versionID)}/diagnostics/${module}`);

export const fetchDiagnostic = async <T>(
  workspaceName: string,
  versionID: string,
  module: string,
  params?: Record<string, string | number | undefined>
) => {
  const response = await httpClient.get<DiagnosticReport<T>>(
    diagnosticPath(workspaceName, versionID, module),
    { params }
  );
  return response.data;
};

export const fetchDiagnosticMarkdown = async (
  workspaceName: string,
  versionID: string,
  module: string,
  params?: Record<string, string | number | undefined>
) => {
  const response = await httpClient.get<string>(
    diagnosticPath(workspaceName, versionID, module),
    {
      params: { ...params, format: 'markdown' },
      responseType: 'text',
    }
  );
  return response.data;
};

export const buildDiagnosticApiUrl = (
  workspaceName: string,
  versionID: string,
  module: string,
  params?: Record<string, string | number | undefined>,
  format: 'json' | 'markdown' = 'markdown'
) => {
  const sp = new URLSearchParams({ format });
  if (params) {
    for (const [k, v] of Object.entries(params)) {
      if (v !== undefined && v !== '') sp.set(k, String(v));
    }
  }
  return `${getApiOrigin()}${API_BASE}${diagnosticPath(workspaceName, versionID, module)}?${sp.toString()}`;
};

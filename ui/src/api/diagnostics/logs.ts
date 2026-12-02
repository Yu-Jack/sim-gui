import { httpClient } from '../http';
import { buildDiagnosticApiUrl, fetchDiagnostic, fetchDiagnosticMarkdown } from './types';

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

export interface LogContentResult {
  path: string;
  mode: string;
  startLine: number;
  endLine: number;
  totalLines: number;
  content: string;
}

export interface LogContentParams {
  path?: string;
  namespace?: string;
  pod?: string;
  container?: string;
  node?: string;
  logFile?: string;
  aroundLine?: number;
  contextLines?: number;
  startLine?: number;
  endLine?: number;
  tailLines?: number;
}

export const getDiagnosticsLogs = (
  workspaceName: string,
  versionID: string,
  params?: LogScanParams
) =>
  fetchDiagnostic<LogScannerData>(
    workspaceName,
    versionID,
    'logs',
    params as Record<string, string | number | undefined>
  );

export const getDiagnosticsLogsMarkdown = (
  workspaceName: string,
  versionID: string,
  params?: LogScanParams
) =>
  fetchDiagnosticMarkdown(
    workspaceName,
    versionID,
    'logs',
    params as Record<string, string | number | undefined>
  );

export const getDiagnosticsLogsApiUrl = (
  workspaceName: string,
  versionID: string,
  params?: LogScanParams,
  format: 'json' | 'markdown' = 'markdown'
) =>
  buildDiagnosticApiUrl(
    workspaceName,
    versionID,
    'logs',
    params as Record<string, string | number | undefined>,
    format
  );

export const getDiagnosticsLogContent = async (
  workspaceName: string,
  versionID: string,
  params: LogContentParams
) => {
  const response = await httpClient.get<LogContentResult>(
    `/workspaces/${workspaceName}/versions/${versionID}/diagnostics/logs/content`,
    { params }
  );
  return response.data;
};

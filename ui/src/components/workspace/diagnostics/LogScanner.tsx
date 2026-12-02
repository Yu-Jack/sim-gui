import React, { useState, useEffect, useRef } from 'react';
import {
  Search,
  Loader2,
  Copy,
  Check,
  Terminal,
  FileText,
  AlertTriangle,
  Info,
  ChevronDown,
  ChevronRight,
  ChevronsUpDown,
  ExternalLink,
  Eye,
} from 'lucide-react';
import {
  getDiagnosticsLogs,
  getDiagnosticsLogsMarkdown,
  getDiagnosticsLogsApiUrl,
  type DiagnosticReport,
  type LogScannerData,
  type LogScanParams,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';
import { extractApiError } from './utils';
import { LogContextDrawer } from './LogContextDrawer';
import type { NodeExplorerSelection } from '../NodeExplorer';

export interface LogScanSelection {
  query: string;
  scope?: 'nodes' | 'pods' | 'all';
  node?: string;
}

interface LogScannerProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  initialSelection?: LogScanSelection;
  onSearchSync?: (selection: LogScanSelection) => void;
  onOpenInNodeExplorer?: (selection: NodeExplorerSelection) => void;
}

const DEFAULT_ERROR_HIGHLIGHT_PATTERN =
  /(pleg is not healthy|killed process|i\/o error|call trace|timed out|segfault|error|fatal|panic|oom)/gi;

const escapeRegExp = (str: string) => str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

const renderHighlightedText = (text: string, query?: string): React.ReactNode => {
  const trimmed = query?.trim();
  const regex = trimmed
    ? new RegExp(`(${escapeRegExp(trimmed)})`, 'gi')
    : DEFAULT_ERROR_HIGHLIGHT_PATTERN;

  const parts = text.split(regex);
  if (parts.length <= 1) return text;

  return parts.map((part, idx) =>
    idx % 2 === 1 ? (
      <mark key={idx} className="bg-amber-400/30 text-amber-200 rounded px-0.5 font-semibold">
        {part}
      </mark>
    ) : (
      <React.Fragment key={idx}>{part}</React.Fragment>
    )
  );
};

export const LogScanner: React.FC<LogScannerProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
  initialSelection,
  onSearchSync,
  onOpenInNodeExplorer,
}) => {
  const [query, setQuery] = useState(initialSelection?.query || '');
  const [scope, setScope] = useState<'nodes' | 'pods' | 'all'>(initialSelection?.scope || 'all');
  const [nodeFilter, setNodeFilter] = useState(initialSelection?.node || '');
  const [report, setReport] = useState<DiagnosticReport<LogScannerData> | null>(null);
  const [loading, setLoading] = useState(Boolean(initialSelection?.query && selectedVersion));
  const [error, setError] = useState<string | null>(null);
  const [copyingMd, setCopyingMd] = useState(false);
  const [copiedPath, setCopiedPath] = useState<string | null>(null);
  const [expandedFiles, setExpandedFiles] = useState<Record<string, boolean>>({});
  const [contextTarget, setContextTarget] = useState<{
    relativePath: string;
    lineNumber: number;
    query?: string;
  } | null>(null);
  const manualSkipKeyRef = useRef<string>('');
  const { showSuccess, showError } = useToast();

  useEffect(() => {
    if (!selectedVersion || !initialSelection?.query?.trim()) return;
    const key = `${selectedVersion}|${initialSelection.query.trim()}|${initialSelection.scope || 'all'}|${initialSelection.node || ''}`;
    if (manualSkipKeyRef.current === key) {
      manualSkipKeyRef.current = '';
      return;
    }
    let cancelled = false;
    setQuery(initialSelection.query);
    setScope(initialSelection.scope || 'all');
    setNodeFilter(initialSelection.node || '');
    setLoading(true);
    setError(null);
    getDiagnosticsLogs(workspaceName, selectedVersion, {
      query: initialSelection.query.trim(),
      scope: initialSelection.scope || 'all',
      node: initialSelection.node || undefined,
    })
      .then((res) => {
        if (cancelled) return;
        setReport(res);
        const matches = res.data?.matches || [];
        const defaultExpanded = matches.length <= 3;
        const nextExpanded: Record<string, boolean> = {};
        matches.forEach((m) => {
          nextExpanded[m.relativePath] = defaultExpanded;
        });
        setExpandedFiles(nextExpanded);
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setError(extractApiError(err, 'Failed to scan bundle logs'));
          setReport(null);
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [workspaceName, selectedVersion, initialSelection]);

  const currentParams = (): LogScanParams => ({
    query: query.trim() || undefined,
    scope,
    node: nodeFilter || undefined,
  });

  const handleVersionSelect = (versionID: string) => {
    onVersionChange(versionID);
    setReport(null);
    setError(null);
    setNodeFilter('');
    setExpandedFiles({});
  };

  const handleScan = async (e?: React.FormEvent) => {
    e?.preventDefault();
    if (!selectedVersion || !query.trim()) return;
    manualSkipKeyRef.current = `${selectedVersion}|${query.trim()}|${scope}|${nodeFilter}`;
    onSearchSync?.({ query: query.trim(), scope, node: nodeFilter || undefined });
    setLoading(true);
    setError(null);
    try {
      const res = await getDiagnosticsLogs(workspaceName, selectedVersion, currentParams());
      setReport(res);
      const matches = res.data?.matches || [];
      const defaultExpanded = matches.length <= 3;
      const nextExpanded: Record<string, boolean> = {};
      matches.forEach((m) => {
        nextExpanded[m.relativePath] = defaultExpanded;
      });
      setExpandedFiles(nextExpanded);
    } catch (err: unknown) {
      setError(extractApiError(err, 'Failed to scan bundle logs'));
      setReport(null);
    } finally {
      setLoading(false);
    }
  };

  const handleCopyMarkdown = async () => {
    if (!selectedVersion) return;
    setCopyingMd(true);
    try {
      const md = await getDiagnosticsLogsMarkdown(workspaceName, selectedVersion, currentParams());
      await navigator.clipboard.writeText(md);
      showSuccess('Copied Log Scan Markdown to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion) return;
    const url = getDiagnosticsLogsApiUrl(workspaceName, selectedVersion, currentParams(), 'markdown');
    await navigator.clipboard.writeText(`curl -s "${url}"`);
    showSuccess('Copied Log Scanner API cURL to clipboard!');
  };

  const data = report?.data;
  const matches = data?.matches || [];
  const allExpanded = matches.length > 0 && matches.every((m) => expandedFiles[m.relativePath]);

  const toggleAllExpanded = () => {
    const target = !allExpanded;
    const next: Record<string, boolean> = {};
    matches.forEach((m) => {
      next[m.relativePath] = target;
    });
    setExpandedFiles(next);
  };

  const toggleFileExpanded = (path: string) => {
    setExpandedFiles((prev) => ({ ...prev, [path]: !prev[path] }));
  };

  const handleCopyPath = async (path: string) => {
    try {
      await navigator.clipboard.writeText(path);
      setCopiedPath(path);
      showSuccess(`Copied path: ${path}`);
      setTimeout(() => {
        setCopiedPath((prev) => (prev === path ? null : prev));
      }, 1500);
    } catch {
      showError('Failed to copy file path');
    }
  };

  return (
    <div className="space-y-6">
      <form
        onSubmit={handleScan}
        className="bg-white p-4 rounded-lg shadow-sm border border-gray-200 space-y-4"
      >
        <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
          <div>
            <label className="block text-xs font-medium text-gray-700 mb-1">Version</label>
            <select
              value={selectedVersion}
              onChange={(e) => handleVersionSelect(e.target.value)}
              className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2"
            >
              {versions.map((v) => (
                <option key={v.id} value={v.id}>
                  {v.id} ({v.name})
                </option>
              ))}
            </select>
          </div>

          <div>
            <label className="block text-xs font-medium text-gray-700 mb-1">Scope</label>
            <select
              value={scope}
              onChange={(e) => setScope(e.target.value as 'nodes' | 'pods' | 'all')}
              className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2"
            >
              <option value="all">All (Node + Pod Logs)</option>
              <option value="nodes">Node Logs (kernel, kubelet, rke2, containerd)</option>
              <option value="pods">Pod Logs (logs/*)</option>
            </select>
          </div>

          <div>
            <label className="block text-xs font-medium text-gray-700 mb-1">Node Filter</label>
            <select
              value={nodeFilter}
              onChange={(e) => setNodeFilter(e.target.value)}
              disabled={scope === 'pods'}
              className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2 disabled:bg-gray-50"
            >
              <option value="">All Nodes</option>
              {(data?.availableNodes || []).map((n) => (
                <option key={n} value={n}>
                  {n}
                </option>
              ))}
            </select>
          </div>
        </div>

        <div className="flex flex-col md:flex-row gap-3 items-stretch md:items-end">
          <div className="flex-1">
            <label className="block text-xs font-medium text-gray-700 mb-1">
              Keyword / Error Message <span className="text-red-500">*</span>
            </label>
            <textarea
              rows={2}
              required
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              onKeyDown={(e) => {
                if ((e.metaKey || e.ctrlKey) && e.key === 'Enter') {
                  handleScan();
                }
              }}
              placeholder="Enter a keyword, error message, PVC/VM/pod name... (Ctrl/Cmd + Enter to scan)"
              className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2 font-mono text-xs resize-y"
            />
          </div>

          <button
            type="submit"
            disabled={loading || !selectedVersion || !query.trim()}
            className="inline-flex justify-center items-center px-5 py-2.5 h-fit border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50"
          >
            {loading ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <Search className="h-4 w-4 mr-1.5" />}
            {loading ? 'Scanning...' : 'Scan Logs'}
          </button>
        </div>

        <div className="flex items-start gap-2 text-xs text-gray-500 bg-gray-50 border border-gray-200/80 rounded-md px-3 py-2">
          <Info className="h-4 w-4 text-gray-400 shrink-0 mt-0.5" />
          <span>
            This tool provides quick keyword and error scanning (showing the latest matching lines per file). For full file browsing, multi-line context, or advanced search across the entire bundle, use VS Code in the <strong>Node Explorer</strong> tab.
          </span>
        </div>

        {report && (
          <div className="flex items-center justify-between pt-2 border-t border-gray-100 flex-wrap gap-2">
            <span className="text-xs text-gray-600">{report.summary}</span>
            <div className="flex items-center gap-2">
              {matches.length > 0 && (
                <button
                  type="button"
                  onClick={toggleAllExpanded}
                  className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
                >
                  <ChevronsUpDown className="h-3.5 w-3.5 mr-1.5" />
                  {allExpanded ? 'Collapse All' : 'Expand All'}
                </button>
              )}
              <button
                type="button"
                onClick={handleCopyMarkdown}
                disabled={copyingMd}
                className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
              >
                {copyingMd ? <Loader2 className="h-3.5 w-3.5 mr-1.5 animate-spin" /> : <Copy className="h-3.5 w-3.5 mr-1.5" />}
                Copy Markdown
              </button>
              <button
                type="button"
                onClick={handleCopyCurl}
                className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
              >
                <Terminal className="h-3.5 w-3.5 mr-1.5" />
                Copy API cURL
              </button>
            </div>
          </div>
        )}
      </form>

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 text-sm text-red-800">{error}</div>
      )}

      {data && !data.extracted && (
        <div className="bg-blue-50 border border-blue-200 rounded-lg p-4 flex items-start gap-3">
          <Info className="h-5 w-5 text-blue-600 shrink-0 mt-0.5" />
          <div className="text-sm text-blue-900">
            <p className="font-medium">Support bundle is not yet extracted</p>
            <p className="mt-1">
              Open the <strong>Node Explorer</strong> tab once for version <code>{selectedVersion}</code> to extract the archive (including <code>nodes/*.zip</code>) into code-server, then come back and scan logs.
            </p>
          </div>
        </div>
      )}

      {data && data.extracted && (
        <div className="space-y-3">
          {matches.length === 0 ? (
            <div className="bg-white rounded-lg border border-gray-200 p-8 text-center text-sm text-gray-500">
              No matching log lines found in {data.summary.filesScanned} scanned files.
            </div>
          ) : (
            matches.map((m) => {
              const isExpanded = !!expandedFiles[m.relativePath];
              return (
                <div key={m.relativePath} className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
                  <div className="w-full px-4 py-2.5 bg-gray-50 hover:bg-gray-100/80 border-b border-gray-200 flex items-center justify-between gap-2 flex-wrap transition-colors">
                    <div className="flex items-center gap-2 min-w-0 flex-1">
                      <button
                        type="button"
                        onClick={() => toggleFileExpanded(m.relativePath)}
                        className="inline-flex items-center gap-2 text-left shrink-0"
                        title={isExpanded ? 'Collapse' : 'Expand'}
                      >
                        {isExpanded ? (
                          <ChevronDown className="h-4 w-4 text-gray-500 shrink-0" />
                        ) : (
                          <ChevronRight className="h-4 w-4 text-gray-500 shrink-0" />
                        )}
                        <FileText className="h-4 w-4 text-indigo-600 shrink-0" />
                        <span className="text-xs px-2 py-0.5 rounded bg-gray-200 text-gray-700 font-medium uppercase shrink-0">
                          {m.source}
                        </span>
                      </button>
                      <span
                        className="font-mono text-xs font-semibold text-gray-900 select-all break-all"
                        title={m.relativePath}
                      >
                        {m.relativePath}
                      </span>
                      <button
                        type="button"
                        onClick={() => handleCopyPath(m.relativePath)}
                        className="p-1 rounded text-gray-400 hover:text-indigo-700 hover:bg-indigo-50 shrink-0"
                        title="Copy file path"
                      >
                        {copiedPath === m.relativePath ? (
                          <Check className="h-3.5 w-3.5 text-green-600" />
                        ) : (
                          <Copy className="h-3.5 w-3.5" />
                        )}
                      </button>
                      {m.lines.length > 0 && (
                        <button
                          type="button"
                          onClick={() =>
                            setContextTarget({
                              relativePath: m.relativePath,
                              lineNumber: m.lines[m.lines.length - 1].lineNumber,
                              query: data.query,
                            })
                          }
                          className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium text-indigo-700 bg-indigo-50 hover:bg-indigo-100 shrink-0"
                          title={`View surrounding lines around L${m.lines[m.lines.length - 1].lineNumber}`}
                        >
                          <Eye className="h-3 w-3" />
                          Context
                        </button>
                      )}
                      {onOpenInNodeExplorer && (
                        <button
                          type="button"
                          onClick={() =>
                            onOpenInNodeExplorer({
                              version: selectedVersion,
                              file: m.relativePath,
                              line: m.lines.length > 0 ? m.lines[m.lines.length - 1].lineNumber : undefined,
                              query: data.query,
                            })
                          }
                          className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium text-gray-700 bg-white border border-gray-300 hover:bg-gray-50 shrink-0"
                          title="Open this file in Node Explorer (VS Code)"
                        >
                          <ExternalLink className="h-3 w-3" />
                          Node Explorer
                        </button>
                      )}
                    </div>
                    <button
                      type="button"
                      onClick={() => toggleFileExpanded(m.relativePath)}
                      className="flex items-center gap-2 shrink-0"
                    >
                      <span className="text-xs text-amber-800 bg-amber-100 px-2 py-0.5 rounded-full font-medium inline-flex items-center gap-1">
                        <AlertTriangle className="h-3 w-3" />
                        {m.totalMatches} match{m.totalMatches > 1 ? 'es' : ''} (last {m.lines.length})
                      </span>
                      <span className="text-xs text-gray-500">{isExpanded ? 'Collapse' : 'Expand'}</span>
                    </button>
                  </div>
                  {isExpanded && (
                    <div className="bg-gray-950 text-gray-100 font-mono text-xs p-3 overflow-x-auto space-y-1">
                      {m.lines.map((line, i) => (
                        <div key={i} className="group flex items-start gap-2 whitespace-pre-wrap break-all">
                          <button
                            type="button"
                            onClick={() =>
                              setContextTarget({
                                relativePath: m.relativePath,
                                lineNumber: line.lineNumber,
                                query: data.query,
                              })
                            }
                            className="text-indigo-400 hover:text-indigo-200 hover:underline select-none shrink-0"
                            title={`View surrounding context around line ${line.lineNumber}`}
                          >
                            L{line.lineNumber}
                          </button>
                          <span className="flex-1">{renderHighlightedText(line.text, data.query)}</span>
                          {onOpenInNodeExplorer && (
                            <button
                              type="button"
                              onClick={() =>
                                onOpenInNodeExplorer({
                                  version: selectedVersion,
                                  file: m.relativePath,
                                  line: line.lineNumber,
                                  query: data.query,
                                })
                              }
                              className="opacity-0 group-hover:opacity-100 focus:opacity-100 text-gray-400 hover:text-indigo-300 shrink-0 transition-opacity"
                              title={`Open line ${line.lineNumber} in Node Explorer`}
                            >
                              <ExternalLink className="h-3.5 w-3.5" />
                            </button>
                          )}
                        </div>
                      ))}
                    </div>
                  )}
                </div>
              );
            })
          )}
        </div>
      )}

      {contextTarget && (
        <LogContextDrawer
          workspaceName={workspaceName}
          versionID={selectedVersion}
          relativePath={contextTarget.relativePath}
          targetLine={contextTarget.lineNumber}
          initialQuery={contextTarget.query}
          onClose={() => setContextTarget(null)}
          onOpenInNodeExplorer={
            onOpenInNodeExplorer
              ? (path, line, q) => {
                  setContextTarget(null);
                  onOpenInNodeExplorer({
                    version: selectedVersion,
                    file: path,
                    line,
                    query: q,
                  });
                }
              : undefined
          }
        />
      )}
    </div>
  );
};

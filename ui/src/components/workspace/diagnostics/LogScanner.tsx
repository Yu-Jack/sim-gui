import React, { useState, useEffect } from 'react';
import {
  Search,
  Loader2,
  Copy,
  Terminal,
  FileText,
  AlertTriangle,
  Info,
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

interface LogScannerProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

export const LogScanner: React.FC<LogScannerProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const [query, setQuery] = useState('');
  const [scope, setScope] = useState<'nodes' | 'pods' | 'all'>('nodes');
  const [nodeFilter, setNodeFilter] = useState('');
  const [report, setReport] = useState<DiagnosticReport<LogScannerData> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  useEffect(() => {
    if (!selectedVersion) return;
    let cancelled = false;
    const load = async () => {
      setLoading(true);
      setError(null);
      try {
        const data = await getDiagnosticsLogs(workspaceName, selectedVersion, { scope: 'nodes' });
        if (!cancelled) setReport(data);
      } catch (err: unknown) {
        if (!cancelled) {
          let msg = 'Failed to scan bundle logs';
          if (err && typeof err === 'object' && 'response' in err) {
            const resp = (err as { response?: { data?: string } }).response;
            if (resp?.data && typeof resp.data === 'string') msg = resp.data;
          }
          setError(msg);
          setReport(null);
        }
      } finally {
        if (!cancelled) setLoading(false);
      }
    };
    load();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, selectedVersion]);

  const currentParams = (): LogScanParams => ({
    query: query.trim() || undefined,
    scope,
    node: nodeFilter || undefined,
  });

  const handleScan = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedVersion) return;
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsLogs(workspaceName, selectedVersion, currentParams());
      setReport(data);
    } catch (err: unknown) {
      let msg = 'Failed to scan bundle logs';
      if (err && typeof err === 'object' && 'response' in err) {
        const resp = (err as { response?: { data?: string } }).response;
        if (resp?.data && typeof resp.data === 'string') msg = resp.data;
      }
      setError(msg);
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

  return (
    <div className="space-y-6">
      <form
        onSubmit={handleScan}
        className="bg-white p-4 rounded-lg shadow-sm border border-gray-200 space-y-3"
      >
        <div className="grid grid-cols-1 md:grid-cols-5 gap-3 items-end">
          <div>
            <label className="block text-xs font-medium text-gray-700 mb-1">Version</label>
            <select
              value={selectedVersion}
              onChange={(e) => onVersionChange(e.target.value)}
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
              <option value="nodes">Node Logs (kernel, kubelet, rke2, containerd)</option>
              <option value="pods">Pod Logs (logs/*)</option>
              <option value="all">All (Nodes + Pods)</option>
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

          <div>
            <label className="block text-xs font-medium text-gray-700 mb-1">
              Keyword (optional)
            </label>
            <input
              type="text"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="Empty = error signatures"
              className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2"
            />
          </div>

          <button
            type="submit"
            disabled={loading || !selectedVersion}
            className="inline-flex justify-center items-center px-3 py-2 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50"
          >
            {loading ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <Search className="h-4 w-4 mr-1.5" />}
            {loading ? 'Scanning...' : 'Scan Logs'}
          </button>
        </div>

        {report && (
          <div className="flex items-center justify-between pt-2 border-t border-gray-100 flex-wrap gap-2">
            <span className="text-xs text-gray-600">{report.summary}</span>
            <div className="flex items-center gap-2">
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
            <p className="font-medium">Support bundle is not yet extracted on disk</p>
            <p className="mt-1">
              Open the <strong>Node Explorer</strong> tab once for version <code>{selectedVersion}</code> to extract the archive (including <code>nodes/*.zip</code>), then come back and scan logs.
            </p>
          </div>
        </div>
      )}

      {data && data.extracted && (
        <div className="space-y-4">
          {data.matches.length === 0 ? (
            <div className="bg-white rounded-lg border border-gray-200 p-8 text-center text-sm text-gray-500">
              No matching log lines found in {data.summary.filesScanned} scanned files.
            </div>
          ) : (
            data.matches.map((m) => (
              <div key={m.relativePath} className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
                <div className="px-4 py-2.5 bg-gray-50 border-b flex items-center justify-between gap-2 flex-wrap">
                  <div className="flex items-center gap-2">
                    <FileText className="h-4 w-4 text-indigo-600" />
                    <span className="text-xs px-2 py-0.5 rounded bg-gray-200 text-gray-700 font-medium uppercase">
                      {m.source}
                    </span>
                    <span className="font-mono text-xs font-semibold text-gray-900">{m.relativePath}</span>
                  </div>
                  <span className="text-xs text-amber-800 bg-amber-100 px-2 py-0.5 rounded-full font-medium inline-flex items-center gap-1">
                    <AlertTriangle className="h-3 w-3" />
                    {m.totalMatches} match{m.totalMatches > 1 ? 'es' : ''} (showing last {m.lines.length})
                  </span>
                </div>
                <div className="bg-gray-950 text-gray-100 font-mono text-xs p-3 overflow-x-auto space-y-1">
                  {m.lines.map((line, i) => (
                    <div key={i} className="whitespace-pre-wrap break-all">
                      <span className="text-gray-500 select-none mr-2">L{line.lineNumber}</span>
                      <span>{line.text}</span>
                    </div>
                  ))}
                </div>
              </div>
            ))
          )}
        </div>
      )}
    </div>
  );
};

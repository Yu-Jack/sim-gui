import React, { useState, useEffect, useCallback } from 'react';
import {
  RefreshCw,
  Loader2,
  CheckCircle2,
  AlertTriangle,
  XCircle,
  Info,
  Copy,
  Terminal,
  HardDrive,
  Server,
  Layers,
  Database,
} from 'lucide-react';
import {
  getDiagnosticsStorage,
  getDiagnosticsStorageMarkdown,
  getDiagnosticsStorageApiUrl,
  type DiagnosticReport,
  type DiagnosticSeverity,
  type StorageDiagnosticsData,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';

interface StorageDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type StorageDetailTab = 'volumes' | 'disks' | 'replicas' | 'pvcs';

const formatBytes = (bytes: number): string => {
  if (!bytes || bytes <= 0) return '-';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(1)} ${units[idx]}`;
};

export const StorageDiagnostics: React.FC<StorageDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const [report, setReport] = useState<DiagnosticReport<StorageDiagnosticsData> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [severityFilter, setSeverityFilter] = useState<'all' | DiagnosticSeverity>('all');
  const [detailTab, setDetailTab] = useState<StorageDetailTab>('volumes');
  const [onlyUnhealthyVols, setOnlyUnhealthyVols] = useState(false);
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  const runScan = useCallback(async (versionID: string) => {
    if (!versionID) return;
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsStorage(workspaceName, versionID);
      setReport(data);
    } catch (err: unknown) {
      let msg = 'Failed to run storage diagnostics';
      if (err && typeof err === 'object' && 'response' in err) {
        const resp = (err as { response?: { data?: string } }).response;
        if (resp?.data && typeof resp.data === 'string') {
          msg = resp.data;
        }
      }
      setError(msg);
      setReport(null);
    } finally {
      setLoading(false);
    }
  }, [workspaceName]);

  useEffect(() => {
    if (!selectedVersion) return;
    let cancelled = false;
    const load = async () => {
      setLoading(true);
      setError(null);
      try {
        const data = await getDiagnosticsStorage(workspaceName, selectedVersion);
        if (!cancelled) setReport(data);
      } catch (err: unknown) {
        if (!cancelled) {
          let msg = 'Failed to run storage diagnostics';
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

  const handleCopyMarkdown = async () => {
    if (!selectedVersion) return;
    setCopyingMd(true);
    try {
      const md = await getDiagnosticsStorageMarkdown(workspaceName, selectedVersion);
      await navigator.clipboard.writeText(md);
      showSuccess('Copied Storage Diagnostics Markdown to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion) return;
    const url = getDiagnosticsStorageApiUrl(workspaceName, selectedVersion, 'markdown');
    await navigator.clipboard.writeText(`curl -s "${url}"`);
    showSuccess('Copied Storage Diagnostics API cURL to clipboard!');
  };

  const statusBannerStyle = (status: string) => {
    switch (status) {
      case 'critical':
        return 'bg-red-50 border-red-200 text-red-900';
      case 'degraded':
        return 'bg-yellow-50 border-yellow-200 text-yellow-900';
      case 'healthy':
        return 'bg-green-50 border-green-200 text-green-900';
      default:
        return 'bg-gray-50 border-gray-200 text-gray-900';
    }
  };

  const severityIcon = (sev: DiagnosticSeverity) => {
    switch (sev) {
      case 'critical':
        return <XCircle className="h-4 w-4 text-red-600 shrink-0 mt-0.5" />;
      case 'warning':
        return <AlertTriangle className="h-4 w-4 text-yellow-600 shrink-0 mt-0.5" />;
      default:
        return <Info className="h-4 w-4 text-blue-600 shrink-0 mt-0.5" />;
    }
  };

  const severityBadge = (sev: DiagnosticSeverity) => {
    switch (sev) {
      case 'critical':
        return 'bg-red-100 text-red-800 border-red-200';
      case 'warning':
        return 'bg-yellow-100 text-yellow-800 border-yellow-200';
      default:
        return 'bg-blue-100 text-blue-800 border-blue-200';
    }
  };

  const data = report?.data;
  const filteredFindings = (report?.findings || []).filter(
    (f) => severityFilter === 'all' || f.severity === severityFilter
  );
  const allDisks = (data?.nodes || []).flatMap((n) => n.disks);
  const displayedVolumes = (data?.volumes || []).filter((v) =>
    !onlyUnhealthyVols
      ? true
      : v.robustness.toLowerCase() === 'faulted' || v.robustness.toLowerCase() === 'degraded'
  );

  return (
    <div className="space-y-6">
      <div className="bg-white p-4 rounded-lg shadow-sm border border-gray-200 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <label className="text-sm font-medium text-gray-700">Version:</label>
          <select
            value={selectedVersion}
            onChange={(e) => onVersionChange(e.target.value)}
            className="rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-1.5"
          >
            {versions.map((v) => (
              <option key={v.id} value={v.id}>
                {v.id} ({v.name})
              </option>
            ))}
          </select>
          <button
            onClick={() => runScan(selectedVersion)}
            disabled={loading || !selectedVersion}
            className="inline-flex items-center px-3 py-1.5 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50"
          >
            {loading ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <RefreshCw className="h-4 w-4 mr-1.5" />}
            {loading ? 'Scanning...' : 'Run Storage Check'}
          </button>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={handleCopyMarkdown}
            disabled={copyingMd || !selectedVersion}
            className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-sm font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
          >
            {copyingMd ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <Copy className="h-4 w-4 mr-1.5" />}
            Copy Markdown
          </button>
          <button
            onClick={handleCopyCurl}
            disabled={!selectedVersion}
            className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-sm font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
          >
            <Terminal className="h-4 w-4 mr-1.5" />
            Copy API cURL
          </button>
        </div>
      </div>

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to run storage diagnostics</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Inspecting Longhorn nodes, disks, volumes, replicas, and PVCs...</p>
        </div>
      )}

      {report && data && (
        <>
          <div className={`rounded-lg border p-4 ${statusBannerStyle(report.status)}`}>
            <div className="flex items-start gap-3">
              {report.status === 'healthy' ? (
                <CheckCircle2 className="h-6 w-6 text-green-600 shrink-0 mt-0.5" />
              ) : report.status === 'critical' ? (
                <XCircle className="h-6 w-6 text-red-600 shrink-0 mt-0.5" />
              ) : (
                <AlertTriangle className="h-6 w-6 text-yellow-600 shrink-0 mt-0.5" />
              )}
              <div>
                <h3 className="text-base font-semibold uppercase tracking-wide">
                  Storage Status: {report.status}
                </h3>
                <p className="text-sm mt-1">{report.summary}</p>
              </div>
            </div>
          </div>

          {/* KPI Cards */}
          <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
            <button
              onClick={() => setDetailTab('disks')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'disks' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Longhorn Nodes / Disks</span>
                <Server className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">
                  {data.summary.longhornNodesReady}/{data.summary.longhornNodesTotal}
                </span>
                <span className="text-xs text-gray-500">nodes ready</span>
              </div>
              {data.summary.disksUnhealthy > 0 && (
                <p className="text-xs text-red-600 mt-1">{data.summary.disksUnhealthy} disk(s) unhealthy/full</p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('volumes')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'volumes' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Longhorn Volumes</span>
                <HardDrive className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">{data.summary.volumesTotal}</span>
                <span className="text-xs text-green-700">{data.summary.volumesHealthy} healthy</span>
              </div>
              {(data.summary.volumesFaulted > 0 || data.summary.volumesDegraded > 0) && (
                <p className="text-xs text-red-600 mt-1">
                  {data.summary.volumesFaulted} faulted · {data.summary.volumesDegraded} degraded
                </p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('replicas')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'replicas' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Failed Replicas</span>
                <Layers className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.replicasFailed > 0 ? 'text-red-600' : 'text-gray-900'}`}>
                  {data.summary.replicasFailed}
                </span>
                <span className="text-xs text-gray-500">/ {data.summary.replicasTotal} total</span>
              </div>
            </button>

            <button
              onClick={() => setDetailTab('pvcs')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'pvcs' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Unbound PVCs</span>
                <Database className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.pvcsUnbound > 0 ? 'text-yellow-700' : 'text-gray-900'}`}>
                  {data.summary.pvcsUnbound}
                </span>
                <span className="text-xs text-gray-500">/ {data.summary.pvcsTotal} total</span>
              </div>
            </button>
          </div>

          {/* Findings */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 py-3 bg-gray-50 border-b border-gray-200 flex flex-wrap items-center justify-between gap-2">
              <h4 className="text-sm font-semibold text-gray-900">Findings ({report.findings.length})</h4>
              <div className="flex items-center gap-1.5 text-xs">
                {(['all', 'critical', 'warning', 'info'] as const).map((level) => {
                  const count =
                    level === 'all'
                      ? report.findings.length
                      : level === 'critical'
                      ? report.counts.critical
                      : level === 'warning'
                      ? report.counts.warning
                      : report.counts.info;
                  return (
                    <button
                      key={level}
                      onClick={() => setSeverityFilter(level)}
                      className={`px-2.5 py-1 rounded-full font-medium capitalize ${
                        severityFilter === level
                          ? 'bg-indigo-600 text-white'
                          : 'bg-white text-gray-600 border border-gray-300 hover:bg-gray-100'
                      }`}
                    >
                      {level} ({count})
                    </button>
                  );
                })}
              </div>
            </div>
            <div className="divide-y divide-gray-100">
              {filteredFindings.length === 0 ? (
                <div className="p-6 text-center text-sm text-gray-500">No findings matching the selected severity.</div>
              ) : (
                filteredFindings.map((f, idx) => (
                  <div key={idx} className="p-4 flex items-start gap-3">
                    {severityIcon(f.severity)}
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className={`text-xs px-2 py-0.5 rounded border font-medium uppercase ${severityBadge(f.severity)}`}>
                          {f.severity}
                        </span>
                        <span className="text-sm font-medium text-gray-900">{f.title}</span>
                        {f.resource && <span className="text-xs font-mono text-gray-500">{f.resource}</span>}
                      </div>
                      <p className="text-sm text-gray-700 mt-1">{f.message}</p>
                      {f.suggestion && <p className="text-xs text-indigo-700 mt-1.5">Next step: {f.suggestion}</p>}
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>

          {/* Detail Tables */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex items-center justify-between flex-wrap gap-2">
              <div className="flex overflow-x-auto gap-6">
                {(
                  [
                    { id: 'volumes', label: `Volumes (${data.volumes.length})` },
                    { id: 'disks', label: `Node Disks (${allDisks.length})` },
                    { id: 'replicas', label: `Failed Replicas (${data.failedReplicas.length})` },
                    { id: 'pvcs', label: `Unbound PVCs (${data.unboundPVCs.length})` },
                  ] as { id: StorageDetailTab; label: string }[]
                ).map((t) => (
                  <button
                    key={t.id}
                    onClick={() => setDetailTab(t.id)}
                    className={`py-3 text-xs font-medium border-b-2 whitespace-nowrap ${
                      detailTab === t.id
                        ? 'border-indigo-600 text-indigo-600'
                        : 'border-transparent text-gray-500 hover:text-gray-700'
                    }`}
                  >
                    {t.label}
                  </button>
                ))}
              </div>

              {detailTab === 'volumes' && (
                <label className="inline-flex items-center gap-1.5 text-xs text-gray-600 py-2 cursor-pointer">
                  <input
                    type="checkbox"
                    checked={onlyUnhealthyVols}
                    onChange={(e) => setOnlyUnhealthyVols(e.target.checked)}
                    className="rounded border-gray-300 text-indigo-600 focus:ring-indigo-500"
                  />
                  Only degraded / faulted
                </label>
              )}
            </div>

            <div className="overflow-x-auto">
              {detailTab === 'volumes' && (
                displayedVolumes.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Longhorn volumes match this filter.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Volume</th>
                        <th className="px-4 py-2.5 text-left">State</th>
                        <th className="px-4 py-2.5 text-left">Robustness</th>
                        <th className="px-4 py-2.5 text-left">Replicas (Run/Spec)</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {displayedVolumes.map((v) => (
                        <tr key={v.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{v.name}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{v.state}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span
                              className={`px-2 py-0.5 rounded font-medium ${
                                v.robustness.toLowerCase() === 'healthy'
                                  ? 'bg-green-100 text-green-800'
                                  : v.robustness.toLowerCase() === 'faulted'
                                  ? 'bg-red-100 text-red-800'
                                  : v.robustness.toLowerCase() === 'degraded'
                                  ? 'bg-yellow-100 text-yellow-800'
                                  : 'bg-gray-100 text-gray-700'
                              }`}
                            >
                              {v.robustness || '-'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
                            {v.runningReplicas}/{v.numberOfReplicas}
                            {v.failedReplicas > 0 && (
                              <span className="ml-1 text-red-600">({v.failedReplicas} failed)</span>
                            )}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{v.currentNodeID || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
                            {v.pvcName ? `${v.pvcNamespace}/${v.pvcName}` : '-'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'disks' && (
                allDisks.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Longhorn node disks found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">Disk / Path</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Available / Max</th>
                        <th className="px-4 py-2.5 text-right">Used %</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {allDisks.map((d) => (
                        <tr key={`${d.nodeName}/${d.diskName}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{d.nodeName}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <div className="font-mono text-gray-900">{d.diskName}</div>
                            <div className="text-gray-500 font-mono text-[11px]">{d.path}</div>
                          </td>
                          <td className="px-4 py-2.5 text-xs space-x-1">
                            <span className={`px-2 py-0.5 rounded font-medium ${d.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {d.ready ? 'Ready' : 'NotReady'}
                            </span>
                            <span className={`px-2 py-0.5 rounded font-medium ${d.schedulable ? 'bg-blue-100 text-blue-800' : 'bg-yellow-100 text-yellow-800'}`}>
                              {d.schedulable ? 'Schedulable' : 'Unschedulable'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
                            {formatBytes(d.storageAvailable)} / {formatBytes(d.storageMaximum)}
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs font-semibold">
                            <span className={d.usedPercent >= 95 ? 'text-red-600' : d.usedPercent >= 85 ? 'text-yellow-700' : 'text-gray-800'}>
                              {d.usedPercent.toFixed(1)}%
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'replicas' && (
                data.failedReplicas.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No failed Longhorn replicas.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Replica</th>
                        <th className="px-4 py-2.5 text-left">Volume</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">Desire → Current</th>
                        <th className="px-4 py-2.5 text-left">Instance Manager</th>
                        <th className="px-4 py-2.5 text-left">Failed At</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.failedReplicas.map((r) => (
                        <tr key={r.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{r.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{r.volumeName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{r.nodeID || '-'}</td>
                          <td className="px-4 py-2.5 text-xs text-red-700 font-medium">
                            {r.desireState ? `${r.desireState} → ` : ''}{r.currentState}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{r.instanceManagerName || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-500">{r.failedAt || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'pvcs' && (
                data.unboundPVCs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">All PVCs are Bound.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                        <th className="px-4 py-2.5 text-left">Phase</th>
                        <th className="px-4 py-2.5 text-left">StorageClass</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unboundPVCs.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.namespace}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.name}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">{p.phase}</span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.storageClass || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

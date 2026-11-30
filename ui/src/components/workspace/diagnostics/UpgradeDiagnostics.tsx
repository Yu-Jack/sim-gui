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
  ArrowUpCircle,
  FileText,
} from 'lucide-react';
import {
  getDiagnosticsUpgrade,
  getDiagnosticsUpgradeMarkdown,
  getDiagnosticsUpgradeApiUrl,
  type DiagnosticReport,
  type DiagnosticSeverity,
  type UpgradeDiagnosticsData,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';

interface UpgradeDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type UpgradeDetailTab = 'upgrades' | 'charts' | 'plans' | 'jobs' | 'logs';

export const UpgradeDiagnostics: React.FC<UpgradeDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const [report, setReport] = useState<DiagnosticReport<UpgradeDiagnosticsData> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [severityFilter, setSeverityFilter] = useState<'all' | DiagnosticSeverity>('all');
  const [detailTab, setDetailTab] = useState<UpgradeDetailTab>('upgrades');
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  const runScan = useCallback(async (versionID: string) => {
    if (!versionID) return;
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsUpgrade(workspaceName, versionID);
      setReport(data);
    } catch (err: unknown) {
      let msg = 'Failed to run upgrade diagnostics';
      if (err && typeof err === 'object' && 'response' in err) {
        const resp = (err as { response?: { data?: string } }).response;
        if (resp?.data && typeof resp.data === 'string') msg = resp.data;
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
        const data = await getDiagnosticsUpgrade(workspaceName, selectedVersion);
        if (!cancelled) setReport(data);
      } catch (err: unknown) {
        if (!cancelled) {
          let msg = 'Failed to run upgrade diagnostics';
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
      const md = await getDiagnosticsUpgradeMarkdown(workspaceName, selectedVersion);
      await navigator.clipboard.writeText(md);
      showSuccess('Copied Upgrade Diagnostics Markdown to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion) return;
    const url = getDiagnosticsUpgradeApiUrl(workspaceName, selectedVersion, 'markdown');
    await navigator.clipboard.writeText(`curl -s "${url}"`);
    showSuccess('Copied Upgrade Diagnostics API cURL to clipboard!');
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
            {loading ? 'Scanning...' : 'Run Upgrade Check'}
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
            <p className="font-medium">Unable to run upgrade diagnostics</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Inspecting Harvester Upgrades, SUC Plans, and Upgrade Jobs...</p>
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
                  Upgrade Status: {report.status}
                </h3>
                <p className="text-sm mt-1">{report.summary}</p>
              </div>
            </div>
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

          {/* Detail Tabs */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'upgrades', label: `Upgrades (${data.upgrades.length + (data.upgradeV2Plans?.length || 0)})` },
                  { id: 'charts', label: `ManagedCharts (${data.managedCharts?.length || 0})` },
                  { id: 'plans', label: `SUC Plans (${data.plans.length})` },
                  { id: 'jobs', label: `Upgrade Jobs (${data.jobs.length})` },
                  { id: 'logs', label: `Bundle Logs (${data.upgradeLogFiles?.length || 0})` },
                ] as { id: UpgradeDetailTab; label: string }[]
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

            <div className="p-4">
              {detailTab === 'upgrades' && (
                data.upgrades.length === 0 && (data.upgradeV2Plans?.length || 0) === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No Harvester Upgrade or UpgradePlan (V2) resources found.</div>
                ) : (
                  <div className="space-y-4">
                    {(data.upgradeV2Plans || []).map((p) => (
                      <div key={`${p.namespace}/${p.name}`} className="border border-indigo-200 rounded-lg overflow-hidden">
                        <div className="px-4 py-3 bg-indigo-50 border-b flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <ArrowUpCircle className="h-4 w-4 text-indigo-600" />
                            <span className="text-xs px-1.5 py-0.5 rounded bg-indigo-600 text-white font-semibold">V2</span>
                            <span className="font-mono text-sm font-semibold text-gray-900">{p.namespace}/{p.name}</span>
                            {p.version && <span className="text-xs font-mono text-gray-600">→ {p.version}</span>}
                          </div>
                          <span className="text-xs px-2.5 py-0.5 rounded-full bg-indigo-100 text-indigo-800 font-medium">
                            {p.currentPhase || 'Unknown'}
                          </span>
                        </div>
                        {p.conditions.length > 0 && (
                          <div className="p-3 flex flex-wrap gap-2">
                            {p.conditions.map((c) => (
                              <span
                                key={c.type}
                                title={c.message || c.reason || ''}
                                className={`text-xs px-2 py-1 rounded border ${
                                  c.status === 'True'
                                    ? 'bg-green-50 border-green-200 text-green-800'
                                    : c.status === 'False'
                                    ? 'bg-red-50 border-red-200 text-red-800'
                                    : 'bg-gray-50 border-gray-200 text-gray-700'
                                }`}
                              >
                                {c.type}: {c.status}
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    ))}
                    {data.upgrades.map((u) => (
                      <div key={`${u.namespace}/${u.name}`} className="border border-gray-200 rounded-lg overflow-hidden">
                        <div className="px-4 py-3 bg-gray-50 border-b flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <ArrowUpCircle className="h-4 w-4 text-indigo-600" />
                            <span className="font-mono text-sm font-semibold text-gray-900">{u.name}</span>
                            <span className="text-xs font-mono text-gray-600">
                              {u.previousVersion || '?'} → {u.targetVersion}
                            </span>
                          </div>
                          <span
                            className={`text-xs px-2.5 py-0.5 rounded-full font-medium ${
                              u.failed
                                ? 'bg-red-100 text-red-800'
                                : u.completed
                                ? 'bg-green-100 text-green-800'
                                : 'bg-blue-100 text-blue-800'
                            }`}
                          >
                            {u.state}
                          </span>
                        </div>

                        {u.nodeStatuses.length > 0 && (
                          <div className="p-3 border-b">
                            <div className="text-xs font-semibold text-gray-600 uppercase mb-2">Node Stages</div>
                            <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                              {u.nodeStatuses.map((ns) => (
                                <div key={ns.nodeName} className="p-2.5 rounded border border-gray-100 bg-gray-50/50 text-xs">
                                  <div className="flex items-center justify-between">
                                    <span className="font-mono font-medium text-gray-900">{ns.nodeName}</span>
                                    <span className="px-2 py-0.5 rounded bg-indigo-50 text-indigo-800 font-medium">{ns.state || '-'}</span>
                                  </div>
                                  {(ns.message || ns.reason) && (
                                    <p className="text-gray-600 mt-1 break-words">{ns.message || ns.reason}</p>
                                  )}
                                </div>
                              ))}
                            </div>
                          </div>
                        )}

                        {u.conditions.length > 0 && (
                          <div className="p-3">
                            <div className="text-xs font-semibold text-gray-600 uppercase mb-2">Conditions</div>
                            <div className="flex flex-wrap gap-2">
                              {u.conditions.map((c) => (
                                <span
                                  key={c.type}
                                  title={c.message || c.reason || ''}
                                  className={`text-xs px-2 py-1 rounded border ${
                                    c.status === 'True'
                                      ? 'bg-green-50 border-green-200 text-green-800'
                                      : c.status === 'False'
                                      ? 'bg-red-50 border-red-200 text-red-800'
                                      : 'bg-gray-50 border-gray-200 text-gray-700'
                                  }`}
                                >
                                  {c.type}: {c.status}
                                </span>
                              ))}
                            </div>
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )
              )}

              {detailTab === 'charts' && (
                (data.managedCharts?.length || 0) === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No ManagedCharts found in fleet-local.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2 text-left">ManagedChart</th>
                        <th className="px-4 py-2 text-left">Status</th>
                        <th className="px-4 py-2 text-left">Ready</th>
                        <th className="px-4 py-2 text-left">Non-Ready Resources / Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {(data.managedCharts || []).map((mc) => (
                        <tr key={mc.name}>
                          <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{mc.name}</td>
                          <td className="px-4 py-2 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${mc.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {mc.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-4 py-2 font-mono text-xs text-gray-600">{mc.readyCount}/{mc.desiredReady}</td>
                          <td className="px-4 py-2 text-xs text-gray-700">
                            {(mc.nonReadyResources || []).length > 0 ? (
                              <ul className="space-y-0.5">
                                {mc.nonReadyResources.map((nr, i) => (
                                  <li key={i} className="font-mono">
                                    {nr.kind}/{nr.namespace ? `${nr.namespace}/` : ''}{nr.name}
                                    {nr.message ? `: ${nr.message}` : ''}
                                  </li>
                                ))}
                              </ul>
                            ) : (
                              mc.message || '-'
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'plans' && (
                data.plans.length === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No System Upgrade Controller plans found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2 text-left">Plan</th>
                        <th className="px-4 py-2 text-left">Version</th>
                        <th className="px-4 py-2 text-left">Applying Nodes</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.plans.map((p) => (
                        <tr key={p.name}>
                          <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{p.name}</td>
                          <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.version || '-'}</td>
                          <td className="px-4 py-2 font-mono text-xs text-gray-700">{p.applying?.join(', ') || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'jobs' && (
                data.jobs.length === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No upgrade jobs found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2 text-left">Namespace</th>
                        <th className="px-4 py-2 text-left">Job</th>
                        <th className="px-4 py-2 text-left">Status</th>
                        <th className="px-4 py-2 text-right">Succeeded / Failed / Active</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.jobs.map((j) => (
                        <tr key={`${j.namespace}/${j.name}`}>
                          <td className="px-4 py-2 font-mono text-xs text-gray-600">{j.namespace}</td>
                          <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{j.name}</td>
                          <td className="px-4 py-2 text-xs">
                            <span
                              className={`px-2 py-0.5 rounded font-medium ${
                                j.status === 'Failed'
                                  ? 'bg-red-100 text-red-800'
                                  : j.status === 'Succeeded'
                                  ? 'bg-green-100 text-green-800'
                                  : 'bg-blue-100 text-blue-800'
                              }`}
                            >
                              {j.status}
                            </span>
                          </td>
                          <td className="px-4 py-2 text-right font-mono text-xs">
                            {j.succeeded} / <span className={j.failed > 0 ? 'text-red-600 font-semibold' : ''}>{j.failed}</span> / {j.active}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'logs' && (
                !data.upgradeLogFiles || data.upgradeLogFiles.length === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">
                    No upgrade log files found in extracted bundle (open Node Explorer first to extract bundle files if needed).
                  </div>
                ) : (
                  <ul className="divide-y divide-gray-100 text-xs font-mono">
                    {data.upgradeLogFiles.map((file) => (
                      <li key={file} className="py-2 px-2 flex items-center gap-2 text-gray-800">
                        <FileText className="h-3.5 w-3.5 text-gray-400 shrink-0" />
                        <span>{file}</span>
                      </li>
                    ))}
                  </ul>
                )
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

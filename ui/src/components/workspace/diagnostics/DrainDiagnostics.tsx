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
} from 'lucide-react';
import {
  getDiagnosticsDrain,
  getDiagnosticsDrainMarkdown,
  getDiagnosticsDrainApiUrl,
  type DiagnosticReport,
  type DiagnosticSeverity,
  type DrainDiagnosticsData,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';

interface DrainDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type DrainDetailTab = 'blockers' | 'pdbs' | 'migrations' | 'pods' | 'nodes';

export const DrainDiagnostics: React.FC<DrainDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const [report, setReport] = useState<DiagnosticReport<DrainDiagnosticsData> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [severityFilter, setSeverityFilter] = useState<'all' | DiagnosticSeverity>('all');
  const [detailTab, setDetailTab] = useState<DrainDetailTab>('blockers');
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  const runScan = useCallback(async (versionID: string) => {
    if (!versionID) return;
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsDrain(workspaceName, versionID);
      setReport(data);
    } catch (err: unknown) {
      let msg = 'Failed to run drain diagnostics';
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
        const data = await getDiagnosticsDrain(workspaceName, selectedVersion);
        if (!cancelled) setReport(data);
      } catch (err: unknown) {
        if (!cancelled) {
          let msg = 'Failed to run drain diagnostics';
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
      const md = await getDiagnosticsDrainMarkdown(workspaceName, selectedVersion);
      await navigator.clipboard.writeText(md);
      showSuccess('Copied Drain Blocker Markdown to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion) return;
    const url = getDiagnosticsDrainApiUrl(workspaceName, selectedVersion, undefined, 'markdown');
    await navigator.clipboard.writeText(`curl -s "${url}"`);
    showSuccess('Copied Drain Blocker API cURL to clipboard!');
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
            {loading ? 'Scanning...' : 'Check Drain Blockers'}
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
            <p className="font-medium">Unable to run drain blocker check</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Analyzing cordoned nodes, Last Healthy Replicas, PDBs, and stuck VMIMs...</p>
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
                <div className="flex items-center gap-2 flex-wrap">
                  <h3 className="text-base font-semibold uppercase tracking-wide">
                    Drain / Maintenance Status: {report.status}
                  </h3>
                  <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                    KubeVirt CPU Model: {data.kubeVirtCPUModel || 'not set'}
                  </span>
                </div>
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
                <div className="p-6 text-center text-sm text-gray-500">No drain blockers detected.</div>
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
                  { id: 'blockers', label: `Last-Replica VMs (${data.lastReplicaBlockers.length})` },
                  { id: 'pdbs', label: `Blocking PDBs (${data.blockingPDBs.length})` },
                  { id: 'migrations', label: `Active Migrations (${data.stuckMigrations.length})` },
                  { id: 'pods', label: `Un-evicted Pods (${data.unevictedPods.length})` },
                  { id: 'nodes', label: `Nodes (${data.nodes.length})` },
                ] as { id: DrainDetailTab; label: string }[]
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

            <div className="overflow-x-auto">
              {detailTab === 'blockers' && (
                data.lastReplicaBlockers.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No VMs blocked by a last healthy Longhorn replica.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                        <th className="px-4 py-2.5 text-left">Longhorn Volume</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.lastReplicaBlockers.map((b, i) => (
                        <tr key={i}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-red-700">{b.nodeName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-900">{b.vmNamespace}/{b.vmName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{b.pvcName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{b.longhornVolume}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'pdbs' && (
                data.blockingPDBs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No zero-disruption PodDisruptionBudgets found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace / PDB</th>
                        <th className="px-4 py-2.5 text-left">Healthy / Desired</th>
                        <th className="px-4 py-2.5 text-right">Expected Pods</th>
                        <th className="px-4 py-2.5 text-right">Disruptions Allowed</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.blockingPDBs.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.namespace}/{p.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{p.currentHealthy} / {p.desiredHealthy}</td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs">{p.expectedPods}</td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs text-red-600 font-semibold">{p.disruptionsAllowed}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'migrations' && (
                data.stuckMigrations.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No active/in-progress VM migrations.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Migration</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                        <th className="px-4 py-2.5 text-left">Phase</th>
                        <th className="px-4 py-2.5 text-left">Source → Target</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.stuckMigrations.map((m) => (
                        <tr key={`${m.namespace}/${m.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{m.namespace}/{m.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{m.vmiName}</td>
                          <td className="px-4 py-2.5 text-xs"><span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">{m.phase}</span></td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{m.sourceNode || '-'} → {m.targetNode || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'pods' && (
                data.unevictedPods.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No un-evicted non-DaemonSet pods on draining/cordoned nodes.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">Namespace / Pod</th>
                        <th className="px-4 py-2.5 text-left">Owner</th>
                        <th className="px-4 py-2.5 text-left">Phase</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unevictedPods.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{p.nodeName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.namespace}/{p.name}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{p.ownerKind || '-'}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{p.phase}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'nodes' && (
                <table className="min-w-full divide-y divide-gray-200 text-sm">
                  <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                    <tr>
                      <th className="px-4 py-2.5 text-left">Node</th>
                      <th className="px-4 py-2.5 text-left">Status</th>
                      <th className="px-4 py-2.5 text-left">Drain Annotations</th>
                      <th className="px-4 py-2.5 text-right">Non-DS Pods</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-gray-100">
                    {data.nodes.map((n) => (
                      <tr key={n.name}>
                        <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{n.name}</td>
                        <td className="px-4 py-2.5 text-xs space-x-1">
                          <span className={`px-2 py-0.5 rounded font-medium ${n.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                            {n.ready ? 'Ready' : 'NotReady'}
                          </span>
                          {n.unschedulable && <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800">Cordoned</span>}
                        </td>
                        <td className="px-4 py-2.5 text-xs text-gray-600">
                          {n.maintainStatus ? `maintain=${n.maintainStatus}` : ''}
                          {n.drainRequested ? ' drain-requested' : ''}
                          {n.drainForced ? ' (forced)' : ''}
                          {!n.maintainStatus && !n.drainRequested ? '-' : ''}
                        </td>
                        <td className="px-4 py-2.5 text-right font-mono text-xs">{n.activePods}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

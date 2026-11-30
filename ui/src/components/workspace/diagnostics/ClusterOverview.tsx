import React, { useState, useEffect, useCallback } from 'react';
import {
  RefreshCw,
  CheckCircle2,
  AlertTriangle,
  XCircle,
  Info,
  Copy,
  Terminal,
  Server,
  Box,
  HardDrive,
  Monitor,
  Bell,
  ArrowUpCircle,
  FolderOpen,
  Loader2,
} from 'lucide-react';
import {
  getDiagnosticsOverview,
  getDiagnosticsOverviewMarkdown,
  getDiagnosticsOverviewApiUrl,
  type DiagnosticReport,
  type DiagnosticSeverity,
  type OverviewData,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';
import { BundleNamespaceCoverage } from './BundleNamespaceCoverage';

interface ClusterOverviewProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type DetailTab = 'nodes' | 'pods' | 'volumes' | 'vms' | 'upgrades' | 'events';

export const ClusterOverview: React.FC<ClusterOverviewProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const [report, setReport] = useState<DiagnosticReport<OverviewData> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [severityFilter, setSeverityFilter] = useState<'all' | DiagnosticSeverity>('all');
  const [detailTab, setDetailTab] = useState<DetailTab>('nodes');
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  const runOverview = useCallback(async (versionID: string) => {
    if (!versionID) return;
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsOverview(workspaceName, versionID);
      setReport(data);
    } catch (err: unknown) {
      let msg = 'Failed to run cluster overview diagnostic';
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
        const data = await getDiagnosticsOverview(workspaceName, selectedVersion);
        if (!cancelled) {
          setReport(data);
        }
      } catch (err: unknown) {
        if (!cancelled) {
          let msg = 'Failed to run cluster overview diagnostic';
          if (err && typeof err === 'object' && 'response' in err) {
            const resp = (err as { response?: { data?: string } }).response;
            if (resp?.data && typeof resp.data === 'string') {
              msg = resp.data;
            }
          }
          setError(msg);
          setReport(null);
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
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
      const md = await getDiagnosticsOverviewMarkdown(workspaceName, selectedVersion);
      await navigator.clipboard.writeText(md);
      showSuccess('Copied Markdown diagnostic report to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion) return;
    const url = getDiagnosticsOverviewApiUrl(workspaceName, selectedVersion, 'markdown');
    const cmd = `curl -s "${url}"`;
    await navigator.clipboard.writeText(cmd);
    showSuccess('Copied Diagnostics API cURL command to clipboard!');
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

  const data = report?.data;
  const filteredFindings = (report?.findings || []).filter(
    (f) => severityFilter === 'all' || f.severity === severityFilter
  );

  return (
    <div className="space-y-6">
      {/* Controls bar */}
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
            onClick={() => runOverview(selectedVersion)}
            disabled={loading || !selectedVersion}
            className="inline-flex items-center px-3 py-1.5 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50"
          >
            {loading ? (
              <Loader2 className="h-4 w-4 mr-1.5 animate-spin" />
            ) : (
              <RefreshCw className="h-4 w-4 mr-1.5" />
            )}
            {loading ? 'Scanning...' : 'Run Overview'}
          </button>
        </div>

        <div className="flex items-center gap-2">
          <button
            onClick={handleCopyMarkdown}
            disabled={copyingMd || !selectedVersion}
            className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-sm font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
            title="Copy Markdown summary for GitHub issues or AI chat"
          >
            {copyingMd ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <Copy className="h-4 w-4 mr-1.5" />}
            Copy Markdown
          </button>
          <button
            onClick={handleCopyCurl}
            disabled={!selectedVersion}
            className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-sm font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
            title="Copy API cURL command for Skills / CLI"
          >
            <Terminal className="h-4 w-4 mr-1.5" />
            Copy API cURL
          </button>
        </div>
      </div>

      {versions.length === 0 && (
        <div className="bg-yellow-50 border border-yellow-200 rounded-lg p-4 text-sm text-yellow-800">
          No versions available in this workspace yet. Upload a support bundle or kubeconfig first.
        </div>
      )}

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to run overview diagnostic</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
            <p className="mt-2 text-xs text-red-700">
              Tip: For support bundle versions, make sure the simulator container is started in the Versions tab.
            </p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Collecting cluster health data in parallel...</p>
          <p className="text-xs text-gray-400 mt-1">Querying nodes, pods, Longhorn volumes, VMs, upgrades, and warning events</p>
        </div>
      )}

      {report && data && (
        <>
          {/* Health Status & Cluster Metadata Banner */}
          <div className={`rounded-lg border p-4 ${statusBannerStyle(report.status)}`}>
            <div className="flex flex-wrap items-start justify-between gap-4">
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
                      Cluster Status: {report.status}
                    </h3>
                    {data.harvesterVersion && (
                      <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                        Harvester {data.harvesterVersion}
                      </span>
                    )}
                    {data.kubernetesVersion && (
                      <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                        K8s {data.kubernetesVersion}
                      </span>
                    )}
                    {report.bundleContext?.versionType && (
                      <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                        {report.bundleContext.versionType}
                      </span>
                    )}
                  </div>
                  <p className="text-sm mt-1">{report.summary}</p>
                  {report.bundleContext?.metadata?.issueDescription && (
                    <p className="text-xs mt-1 opacity-80">
                      Bundle Description: {report.bundleContext.metadata.issueDescription}
                      {report.bundleContext.metadata.bundleCreatedAt
                        ? ` (${report.bundleContext.metadata.bundleCreatedAt})`
                        : ''}
                    </p>
                  )}
                </div>
              </div>

              {report.bundleContext?.hasExtractedFiles && (
                <div className="text-xs bg-white/70 rounded px-2.5 py-1.5 border border-black/10 flex items-center gap-1.5">
                  <FolderOpen className="h-3.5 w-3.5 shrink-0" />
                  <span>
                    Extracted files ready ({report.bundleContext.hasPodLogs ? 'pod logs' : ''}
                    {report.bundleContext.hasPodLogs && report.bundleContext.hasNodeLogs ? ' + ' : ''}
                    {report.bundleContext.hasNodeLogs ? 'node logs' : ''})
                  </span>
                </div>
              )}
            </div>
          </div>

          <BundleNamespaceCoverage bundleContext={report.bundleContext} />

          {/* KPI Summary Cards */}
          <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
            <button
              onClick={() => setDetailTab('nodes')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'nodes' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Nodes</span>
                <Server className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">
                  {data.summary.nodesReady}/{data.summary.nodesTotal}
                </span>
                <span className="text-xs text-gray-500">Ready</span>
              </div>
              {data.summary.nodesNotReady > 0 && (
                <p className="text-xs text-red-600 mt-1">{data.summary.nodesNotReady} NotReady</p>
              )}
              {data.summary.nodesUnschedulable > 0 && (
                <p className="text-xs text-yellow-700 mt-0.5">{data.summary.nodesUnschedulable} Cordoned</p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('pods')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'pods' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Unhealthy Pods</span>
                <Box className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.podsUnhealthy > 0 ? 'text-red-600' : 'text-gray-900'}`}>
                  {data.summary.podsUnhealthy}
                </span>
                <span className="text-xs text-gray-500">/ {data.summary.podsTotal} total</span>
              </div>
            </button>

            <button
              onClick={() => setDetailTab('volumes')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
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
                  {data.summary.volumesFaulted > 0 ? `${data.summary.volumesFaulted} faulted ` : ''}
                  {data.summary.volumesDegraded > 0 ? `${data.summary.volumesDegraded} degraded` : ''}
                </p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('vms')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'vms' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>VirtualMachines</span>
                <Monitor className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">{data.summary.vmsTotal}</span>
                <span className="text-xs text-gray-500">{data.summary.vmsRunning} running</span>
              </div>
              {data.summary.vmsAbnormal > 0 && (
                <p className="text-xs text-yellow-700 mt-1">{data.summary.vmsAbnormal} abnormal</p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('events')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'events' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Warning Events</span>
                <Bell className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.warningEventsTotal > 0 ? 'text-yellow-700' : 'text-gray-900'}`}>
                  {data.summary.warningEventsTotal}
                </span>
                <span className="text-xs text-gray-500">warnings</span>
              </div>
            </button>
          </div>

          {/* Findings Section */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 py-3 bg-gray-50 border-b border-gray-200 flex flex-wrap items-center justify-between gap-2">
              <h4 className="text-sm font-semibold text-gray-900">
                Findings ({report.findings.length})
              </h4>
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
                      className={`px-2.5 py-1 rounded-full font-medium capitalize transition-colors ${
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
                <div className="p-6 text-center text-sm text-gray-500">
                  No findings matching the selected severity filter.
                </div>
              ) : (
                filteredFindings.map((f, idx) => (
                  <div key={idx} className="p-4 flex items-start gap-3">
                    {severityIcon(f.severity)}
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className={`text-xs px-2 py-0.5 rounded border font-medium uppercase ${severityBadge(f.severity)}`}>
                          {f.severity}
                        </span>
                        <span className="text-xs px-2 py-0.5 rounded bg-gray-100 text-gray-700 font-mono">
                          {f.category}
                        </span>
                        <span className="text-sm font-medium text-gray-900">{f.title}</span>
                        {f.resource && (
                          <span className="text-xs font-mono text-gray-500">{f.resource}</span>
                        )}
                      </div>
                      <p className="text-sm text-gray-700 mt-1 break-words">{f.message}</p>
                      {f.suggestion && (
                        <p className="text-xs text-indigo-700 mt-1.5">
                          Next step: {f.suggestion}
                        </p>
                      )}
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>

          {/* Detail Tables */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'nodes', label: `Nodes (${data.nodes.length})` },
                  { id: 'pods', label: `Unhealthy Pods (${data.unhealthyPods.length})` },
                  { id: 'volumes', label: `Unhealthy Volumes (${data.unhealthyVolumes.length})` },
                  { id: 'vms', label: `Abnormal VMs (${data.abnormalVMs.length})` },
                  { id: 'upgrades', label: `Upgrades (${data.upgrades.length})` },
                  { id: 'events', label: `Warning Events (${data.recentWarningEvents.length})` },
                ] as { id: DetailTab; label: string }[]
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
              {detailTab === 'nodes' && (
                <table className="min-w-full divide-y divide-gray-200 text-sm">
                  <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                    <tr>
                      <th className="px-4 py-2.5 text-left">Node</th>
                      <th className="px-4 py-2.5 text-left">Status</th>
                      <th className="px-4 py-2.5 text-left">Roles</th>
                      <th className="px-4 py-2.5 text-left">Kubelet</th>
                      <th className="px-4 py-2.5 text-left">Pressures / Taints</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-gray-100">
                    {data.nodes.map((n) => (
                      <tr key={n.name}>
                        <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{n.name}</td>
                        <td className="px-4 py-2.5">
                          <span
                            className={`text-xs px-2 py-0.5 rounded-full font-medium ${
                              n.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                            }`}
                          >
                            {n.ready ? 'Ready' : 'NotReady'}
                          </span>
                          {n.unschedulable && (
                            <span className="ml-1.5 text-xs px-2 py-0.5 rounded-full bg-yellow-100 text-yellow-800">
                              Cordoned
                            </span>
                          )}
                        </td>
                        <td className="px-4 py-2.5 text-xs text-gray-600">{n.roles.join(', ') || '-'}</td>
                        <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{n.kubeletVersion}</td>
                        <td className="px-4 py-2.5 text-xs text-gray-600">
                          {n.pressures.length > 0 && (
                            <span className="text-red-700 font-medium mr-2">{n.pressures.join(', ')}</span>
                          )}
                          {n.taints.length > 0 ? n.taints.join(', ') : n.pressures.length === 0 ? 'None' : ''}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}

              {detailTab === 'pods' && (
                data.unhealthyPods.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">All pods are healthy.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace</th>
                        <th className="px-4 py-2.5 text-left">Pod</th>
                        <th className="px-4 py-2.5 text-left">Ready</th>
                        <th className="px-4 py-2.5 text-left">Reason / Phase</th>
                        <th className="px-4 py-2.5 text-right">Restarts</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unhealthyPods.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.namespace}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.readyCount}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className="px-2 py-0.5 rounded bg-red-100 text-red-800 font-medium">{p.reason}</span>
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs text-gray-900">{p.restarts}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.nodeName || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'volumes' && (
                data.unhealthyVolumes.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No degraded or faulted Longhorn volumes.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Volume</th>
                        <th className="px-4 py-2.5 text-left">State</th>
                        <th className="px-4 py-2.5 text-left">Robustness</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unhealthyVolumes.map((v) => (
                        <tr key={v.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{v.name}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{v.state}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span
                              className={`px-2 py-0.5 rounded font-medium ${
                                v.robustness.toLowerCase() === 'faulted'
                                  ? 'bg-red-100 text-red-800'
                                  : 'bg-yellow-100 text-yellow-800'
                              }`}
                            >
                              {v.robustness}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{v.nodeID || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
                            {v.pvcName ? `${v.pvcNamespace}/${v.pvcName}` : '-'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'vms' && (
                data.abnormalVMs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">All VirtualMachines are Running or Stopped normally.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Reason</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.abnormalVMs.map((vm) => (
                        <tr key={`${vm.namespace}/${vm.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{vm.namespace}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{vm.name}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">
                              {vm.printableStatus}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{vm.reason || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'upgrades' && (
                data.upgrades.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Harvester Upgrade resources found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Upgrade</th>
                        <th className="px-4 py-2.5 text-left">Target Version</th>
                        <th className="px-4 py-2.5 text-left">State</th>
                        <th className="px-4 py-2.5 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.upgrades.map((u) => (
                        <tr key={`${u.namespace}/${u.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900 flex items-center gap-1.5">
                            <ArrowUpCircle className="h-4 w-4 text-indigo-500" />
                            {u.name}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{u.version}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span
                              className={`px-2 py-0.5 rounded font-medium ${
                                u.failed
                                  ? 'bg-red-100 text-red-800'
                                  : u.completed
                                  ? 'bg-green-100 text-green-800'
                                  : 'bg-blue-100 text-blue-800'
                              }`}
                            >
                              {u.state}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{u.message || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'events' && (
                data.recentWarningEvents.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Warning events found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Last Seen</th>
                        <th className="px-4 py-2.5 text-left">Reason</th>
                        <th className="px-4 py-2.5 text-left">Object</th>
                        <th className="px-4 py-2.5 text-right">Count</th>
                        <th className="px-4 py-2.5 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.recentWarningEvents.map((e, idx) => (
                        <tr key={idx}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-500 whitespace-nowrap">{e.lastTimestamp}</td>
                          <td className="px-4 py-2.5 text-xs font-medium text-yellow-800 whitespace-nowrap">{e.reason}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700 whitespace-nowrap">
                            {e.involvedKind}/{e.involvedName}
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs text-gray-700">{e.count}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-700 break-words max-w-xl">{e.message}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}
            </div>
          </div>

          {report.warnings && report.warnings.length > 0 && (
            <div className="bg-gray-50 border border-gray-200 rounded-lg p-3 text-xs text-gray-600">
              <span className="font-medium">Collection warnings:</span> {report.warnings.join(' | ')}
            </div>
          )}
        </>
      )}
    </div>
  );
};

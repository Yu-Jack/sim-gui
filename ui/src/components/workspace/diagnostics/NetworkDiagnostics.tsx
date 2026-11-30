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
  getDiagnosticsNetwork,
  getDiagnosticsNetworkMarkdown,
  getDiagnosticsNetworkApiUrl,
  type DiagnosticReport,
  type DiagnosticSeverity,
  type NetworkDiagnosticsData,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';
import { BundleNamespaceCoverage } from './BundleNamespaceCoverage';

interface NetworkDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type NetworkDetailTab = 'vlanStatuses' | 'clusterNetworks' | 'vlanConfigs' | 'nads';

export const NetworkDiagnostics: React.FC<NetworkDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const [report, setReport] = useState<DiagnosticReport<NetworkDiagnosticsData> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [severityFilter, setSeverityFilter] = useState<'all' | DiagnosticSeverity>('all');
  const [detailTab, setDetailTab] = useState<NetworkDetailTab>('vlanStatuses');
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  const runScan = useCallback(async (versionID: string) => {
    if (!versionID) return;
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsNetwork(workspaceName, versionID);
      setReport(data);
    } catch (err: unknown) {
      let msg = 'Failed to run network diagnostics';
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
        const data = await getDiagnosticsNetwork(workspaceName, selectedVersion);
        if (!cancelled) setReport(data);
      } catch (err: unknown) {
        if (!cancelled) {
          let msg = 'Failed to run network diagnostics';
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
      const md = await getDiagnosticsNetworkMarkdown(workspaceName, selectedVersion);
      await navigator.clipboard.writeText(md);
      showSuccess('Copied Network Diagnostics Markdown to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion) return;
    const url = getDiagnosticsNetworkApiUrl(workspaceName, selectedVersion, 'markdown');
    await navigator.clipboard.writeText(`curl -s "${url}"`);
    showSuccess('Copied Network Diagnostics API cURL to clipboard!');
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
            {loading ? 'Scanning...' : 'Run Network Check'}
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
            <p className="font-medium">Unable to run network diagnostics</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Inspecting ClusterNetworks, VlanConfigs, VlanStatuses, and NADs...</p>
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
                  Network Status: {report.status}
                </h3>
                <p className="text-sm mt-1">{report.summary}</p>
              </div>
            </div>
          </div>

          <BundleNamespaceCoverage bundleContext={report.bundleContext} />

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
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'vlanStatuses', label: `VlanStatuses (${data.vlanStatuses.length})` },
                  { id: 'clusterNetworks', label: `ClusterNetworks (${data.clusterNetworks.length})` },
                  { id: 'vlanConfigs', label: `VlanConfigs (${data.vlanConfigs.length})` },
                  { id: 'nads', label: `NADs (${data.nads.length})` },
                ] as { id: NetworkDetailTab; label: string }[]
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
              {detailTab === 'vlanStatuses' && (
                data.vlanStatuses.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No VlanStatus resources found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">ClusterNetwork</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">VlanConfig</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.vlanStatuses.map((vs) => (
                        <tr key={vs.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{vs.clusterNetwork}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{vs.node}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{vs.vlanConfig || '-'}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${vs.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {vs.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{vs.message || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'clusterNetworks' && (
                data.clusterNetworks.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No ClusterNetworks found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Name</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Description / Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.clusterNetworks.map((cn) => (
                        <tr key={cn.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{cn.name}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${cn.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {cn.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{cn.message || cn.description || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'vlanConfigs' && (
                data.vlanConfigs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No VlanConfigs found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Name</th>
                        <th className="px-4 py-2.5 text-left">ClusterNetwork</th>
                        <th className="px-4 py-2.5 text-left">Uplink NICs</th>
                        <th className="px-4 py-2.5 text-left">Bond / MTU</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.vlanConfigs.map((vc) => (
                        <tr key={vc.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{vc.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{vc.clusterNetwork}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{vc.uplinkNICs?.join(', ') || '-'}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">
                            {vc.bondMode || '-'}{vc.mtu ? ` / MTU ${vc.mtu}` : ''}
                          </td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${vc.applied ? 'bg-green-100 text-green-800' : 'bg-yellow-100 text-yellow-800'}`}>
                              {vc.applied ? 'Applied' : 'Failed'}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'nads' && (
                data.nads.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No NetworkAttachmentDefinitions found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace / Name</th>
                        <th className="px-4 py-2.5 text-left">ClusterNetwork</th>
                        <th className="px-4 py-2.5 text-left">Bridge</th>
                        <th className="px-4 py-2.5 text-left">VLAN</th>
                        <th className="px-4 py-2.5 text-left">Config</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.nads.map((n) => (
                        <tr key={`${n.namespace}/${n.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            {n.namespace}/{n.name}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{n.clusterNetwork || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{n.bridge || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
                            {n.vlanID !== undefined && n.vlanID !== null ? n.vlanID : '-'}
                          </td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${n.validConfig ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {n.validConfig ? 'Valid' : 'Invalid JSON'}
                            </span>
                          </td>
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

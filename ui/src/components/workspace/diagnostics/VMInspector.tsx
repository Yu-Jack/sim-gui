import React, { useState, useEffect } from 'react';
import {
  Search,
  Loader2,
  CheckCircle2,
  AlertTriangle,
  XCircle,
  Info,
  Copy,
  Terminal,
  HardDrive,
  Box,
  Network,
  Bell,
  Cpu,
  Server,
} from 'lucide-react';
import {
  getNamespaces,
  getResources,
  getDiagnosticsVM,
  getDiagnosticsVMMarkdown,
  getDiagnosticsVMApiUrl,
  type DiagnosticReport,
  type DiagnosticSeverity,
  type VMInspectorData,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';

interface VMInspectorProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type VMDetailTab = 'storage' | 'pods' | 'networks' | 'events';

export const VMInspector: React.FC<VMInspectorProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const [namespace, setNamespace] = useState('');
  const [vmName, setVmName] = useState('');
  const [availableNamespaces, setAvailableNamespaces] = useState<string[]>([]);
  const [availableVMs, setAvailableVMs] = useState<string[]>([]);
  const [loadingNamespaces, setLoadingNamespaces] = useState(false);
  const [loadingVMs, setLoadingVMs] = useState(false);
  const [showNamespaceSuggestions, setShowNamespaceSuggestions] = useState(false);
  const [showVMSuggestions, setShowVMSuggestions] = useState(false);

  const [report, setReport] = useState<DiagnosticReport<VMInspectorData> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [severityFilter, setSeverityFilter] = useState<'all' | DiagnosticSeverity>('all');
  const [detailTab, setDetailTab] = useState<VMDetailTab>('storage');
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  useEffect(() => {
    if (!selectedVersion) return;
    let cancelled = false;
    const load = async () => {
      setLoadingNamespaces(true);
      try {
        const nsList = await getNamespaces(workspaceName, selectedVersion);
        if (!cancelled) {
          setAvailableNamespaces(nsList || []);
        }
      } catch {
        if (!cancelled) {
          setAvailableNamespaces([]);
        }
      } finally {
        if (!cancelled) {
          setLoadingNamespaces(false);
        }
      }
    };
    load();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, selectedVersion]);

  useEffect(() => {
    if (!selectedVersion || !namespace) {
      return;
    }
    let cancelled = false;
    const load = async () => {
      setLoadingVMs(true);
      try {
        const vms = await getResources(workspaceName, namespace, 'virtualmachines', '', selectedVersion);
        if (!cancelled) {
          setAvailableVMs(vms || []);
        }
      } catch {
        if (!cancelled) {
          setAvailableVMs([]);
        }
      } finally {
        if (!cancelled) {
          setLoadingVMs(false);
        }
      }
    };
    load();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, selectedVersion, namespace]);

  const handleInspect = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedVersion || !namespace.trim() || !vmName.trim()) return;

    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsVM(workspaceName, selectedVersion, namespace.trim(), vmName.trim());
      setReport(data);
    } catch (err: unknown) {
      let msg = 'Failed to inspect VirtualMachine';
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
  };

  const handleCopyMarkdown = async () => {
    if (!selectedVersion || !namespace.trim() || !vmName.trim()) return;
    setCopyingMd(true);
    try {
      const md = await getDiagnosticsVMMarkdown(workspaceName, selectedVersion, namespace.trim(), vmName.trim());
      await navigator.clipboard.writeText(md);
      showSuccess('Copied VM Inspector Markdown report to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion || !namespace.trim() || !vmName.trim()) return;
    const url = getDiagnosticsVMApiUrl(workspaceName, selectedVersion, namespace.trim(), vmName.trim(), 'markdown');
    await navigator.clipboard.writeText(`curl -s "${url}"`);
    showSuccess('Copied VM Inspector API cURL command to clipboard!');
  };

  const filteredNamespaces = availableNamespaces.filter((ns) =>
    ns.toLowerCase().includes(namespace.toLowerCase())
  );
  const filteredVMs = (namespace ? availableVMs : []).filter((vm) =>
    vm.toLowerCase().includes(vmName.toLowerCase())
  );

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
      {/* Query Form */}
      <form
        onSubmit={handleInspect}
        className="bg-white p-4 rounded-lg shadow-sm border border-gray-200 space-y-4"
      >
        <div className="grid grid-cols-1 md:grid-cols-4 gap-3 items-end">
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

          <div className="relative">
            <label className="block text-xs font-medium text-gray-700 mb-1">
              Namespace {loadingNamespaces && <Loader2 className="inline h-3 w-3 animate-spin ml-1" />}
            </label>
            <input
              type="text"
              value={namespace}
              onChange={(e) => {
                setNamespace(e.target.value);
                setVmName('');
              }}
              onFocus={() => setShowNamespaceSuggestions(true)}
              onBlur={() => setTimeout(() => setShowNamespaceSuggestions(false), 200)}
              placeholder="e.g. default"
              className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2"
              autoComplete="off"
            />
            {showNamespaceSuggestions && filteredNamespaces.length > 0 && (
              <ul className="absolute z-20 mt-1 w-full bg-white shadow-lg max-h-60 rounded-md py-1 text-sm ring-1 ring-black ring-opacity-5 overflow-auto">
                {filteredNamespaces.map((ns) => (
                  <li
                    key={ns}
                    onMouseDown={() => {
                      setNamespace(ns);
                      setVmName('');
                      setShowNamespaceSuggestions(false);
                    }}
                    className="cursor-pointer select-none py-2 px-3 hover:bg-indigo-50 text-gray-900"
                  >
                    {ns}
                  </li>
                ))}
              </ul>
            )}
          </div>

          <div className="relative">
            <label className="block text-xs font-medium text-gray-700 mb-1">
              VirtualMachine {loadingVMs && <Loader2 className="inline h-3 w-3 animate-spin ml-1" />}
            </label>
            <input
              type="text"
              value={vmName}
              onChange={(e) => setVmName(e.target.value)}
              onFocus={() => setShowVMSuggestions(true)}
              onBlur={() => setTimeout(() => setShowVMSuggestions(false), 200)}
              placeholder="Select or type VM name"
              className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2"
              autoComplete="off"
            />
            {showVMSuggestions && filteredVMs.length > 0 && (
              <ul className="absolute z-20 mt-1 w-full bg-white shadow-lg max-h-60 rounded-md py-1 text-sm ring-1 ring-black ring-opacity-5 overflow-auto">
                {filteredVMs.map((vm) => (
                  <li
                    key={vm}
                    onMouseDown={() => {
                      setVmName(vm);
                      setShowVMSuggestions(false);
                    }}
                    className="cursor-pointer select-none py-2 px-3 hover:bg-indigo-50 text-gray-900"
                  >
                    {vm}
                  </li>
                ))}
              </ul>
            )}
          </div>

          <div className="flex items-center gap-2">
            <button
              type="submit"
              disabled={loading || !selectedVersion || !namespace.trim() || !vmName.trim()}
              className="flex-1 inline-flex justify-center items-center px-3 py-2 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50"
            >
              {loading ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <Search className="h-4 w-4 mr-1.5" />}
              {loading ? 'Inspecting...' : 'Inspect VM'}
            </button>
          </div>
        </div>

        {report && (
          <div className="flex items-center justify-end gap-2 pt-2 border-t border-gray-100">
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
        )}
      </form>

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to inspect VM</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {report && data && (
        <>
          {/* Health & VM Identity Banner */}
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
                    <h3 className="text-base font-semibold">
                      {data.vm.namespace}/{data.vm.name}
                    </h3>
                    <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                      {data.vm.printableStatus}
                    </span>
                    <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                      Ready: {String(data.vm.ready)}
                    </span>
                    {data.vmi.exists && data.vmi.nodeName && (
                      <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20 inline-flex items-center gap-1">
                        <Server className="h-3 w-3" />
                        {data.vmi.nodeName}
                      </span>
                    )}
                    {(data.vm.cpuCores || data.vm.memory) && (
                      <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20 inline-flex items-center gap-1">
                        <Cpu className="h-3 w-3" />
                        {data.vm.cpuCores || '-'} vCPU / {data.vm.memory || '-'}
                      </span>
                    )}
                    {data.vmi.guestOS && (
                      <span className="text-xs px-2 py-0.5 rounded bg-white/80 border border-current/20">
                        {data.vmi.guestOS}
                      </span>
                    )}
                  </div>
                  <p className="text-sm mt-1">{report.summary}</p>
                </div>
              </div>
            </div>
          </div>

          {/* Findings */}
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
                        {f.resource && <span className="text-xs font-mono text-gray-500">{f.resource}</span>}
                      </div>
                      <p className="text-sm text-gray-700 mt-1 break-words">{f.message}</p>
                      {f.suggestion && (
                        <p className="text-xs text-indigo-700 mt-1.5">Next step: {f.suggestion}</p>
                      )}
                    </div>
                  </div>
                ))
              )}
            </div>
          </div>

          {/* 360° Detail Tabs */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'storage', label: `Storage Chain (${data.volumes.length})`, icon: HardDrive },
                  { id: 'pods', label: `Pods (${data.pods.length}) & Migrations (${data.migrations.length})`, icon: Box },
                  { id: 'networks', label: `Networks (${data.networks.length})`, icon: Network },
                  { id: 'events', label: `Events (${data.events.length})`, icon: Bell },
                ] as { id: VMDetailTab; label: string; icon: React.ElementType }[]
              ).map((t) => {
                const Icon = t.icon;
                return (
                  <button
                    key={t.id}
                    onClick={() => setDetailTab(t.id)}
                    className={`py-3 text-xs font-medium border-b-2 whitespace-nowrap inline-flex items-center gap-1.5 ${
                      detailTab === t.id
                        ? 'border-indigo-600 text-indigo-600'
                        : 'border-transparent text-gray-500 hover:text-gray-700'
                    }`}
                  >
                    <Icon className="h-3.5 w-3.5" />
                    {t.label}
                  </button>
                );
              })}
            </div>

            <div className="overflow-x-auto">
              {detailTab === 'storage' && (
                data.volumes.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No volumes defined on this VM.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Disk</th>
                        <th className="px-4 py-2.5 text-left">Source</th>
                        <th className="px-4 py-2.5 text-left">PVC / Phase</th>
                        <th className="px-4 py-2.5 text-left">Capacity / SC</th>
                        <th className="px-4 py-2.5 text-left">Longhorn Volume</th>
                        <th className="px-4 py-2.5 text-left">State / Robustness</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.volumes.map((v) => (
                        <tr key={v.diskName}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{v.diskName}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{v.sourceType}</td>
                          <td className="px-4 py-2.5 text-xs">
                            {v.pvcName ? (
                              <div className="flex items-center gap-1.5">
                                <span className="font-mono text-gray-900">{v.pvcName}</span>
                                {v.pvcPhase && (
                                  <span
                                    className={`px-1.5 py-0.5 rounded text-[11px] font-medium ${
                                      v.pvcPhase === 'Bound'
                                        ? 'bg-green-100 text-green-800'
                                        : 'bg-red-100 text-red-800'
                                    }`}
                                  >
                                    {v.pvcPhase}
                                  </span>
                                )}
                              </div>
                            ) : (
                              '-'
                            )}
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">
                            {v.capacity || '-'}{v.storageClass ? ` (${v.storageClass})` : ''}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{v.longhornVolumeName || '-'}</td>
                          <td className="px-4 py-2.5 text-xs">
                            {v.longhornRobustness ? (
                              <span
                                className={`px-2 py-0.5 rounded font-medium ${
                                  v.longhornRobustness.toLowerCase() === 'healthy'
                                    ? 'bg-green-100 text-green-800'
                                    : v.longhornRobustness.toLowerCase() === 'faulted'
                                    ? 'bg-red-100 text-red-800'
                                    : 'bg-yellow-100 text-yellow-800'
                                }`}
                              >
                                {v.longhornState} / {v.longhornRobustness}
                              </span>
                            ) : (
                              v.longhornState || '-'
                            )}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{v.currentNodeID || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'pods' && (
                <div className="divide-y divide-gray-200">
                  <div>
                    <div className="px-4 py-2 bg-gray-50 text-xs font-semibold text-gray-700">virt-launcher Pods</div>
                    {data.pods.length === 0 ? (
                      <div className="p-4 text-sm text-gray-500">No pods found for this VM.</div>
                    ) : (
                      <table className="min-w-full divide-y divide-gray-100 text-sm">
                        <thead className="bg-gray-50/50 text-xs uppercase text-gray-500">
                          <tr>
                            <th className="px-4 py-2 text-left">Pod</th>
                            <th className="px-4 py-2 text-left">Phase</th>
                            <th className="px-4 py-2 text-left">Ready</th>
                            <th className="px-4 py-2 text-right">Restarts</th>
                            <th className="px-4 py-2 text-left">Node</th>
                            <th className="px-4 py-2 text-left">Pod IP</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-gray-100">
                          {data.pods.map((p) => (
                            <tr key={p.name}>
                              <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{p.name}</td>
                              <td className="px-4 py-2 text-xs">{p.phase}{p.reason ? ` (${p.reason})` : ''}</td>
                              <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.readyCount}</td>
                              <td className="px-4 py-2 text-right font-mono text-xs">{p.restarts}</td>
                              <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.nodeName || '-'}</td>
                              <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.podIP || '-'}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    )}
                  </div>

                  <div>
                    <div className="px-4 py-2 bg-gray-50 text-xs font-semibold text-gray-700">Live Migrations (VMIM)</div>
                    {data.migrations.length === 0 ? (
                      <div className="p-4 text-sm text-gray-500">No migration history found for this VM.</div>
                    ) : (
                      <table className="min-w-full divide-y divide-gray-100 text-sm">
                        <thead className="bg-gray-50/50 text-xs uppercase text-gray-500">
                          <tr>
                            <th className="px-4 py-2 text-left">Migration</th>
                            <th className="px-4 py-2 text-left">Phase</th>
                            <th className="px-4 py-2 text-left">Source → Target</th>
                            <th className="px-4 py-2 text-left">Failure Reason</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-gray-100">
                          {data.migrations.map((m) => (
                            <tr key={m.name}>
                              <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{m.name}</td>
                              <td className="px-4 py-2 text-xs">
                                <span
                                  className={`px-2 py-0.5 rounded font-medium ${
                                    m.failed
                                      ? 'bg-red-100 text-red-800'
                                      : m.completed
                                      ? 'bg-green-100 text-green-800'
                                      : 'bg-blue-100 text-blue-800'
                                  }`}
                                >
                                  {m.phase || (m.failed ? 'Failed' : m.completed ? 'Succeeded' : 'Running')}
                                </span>
                              </td>
                              <td className="px-4 py-2 font-mono text-xs text-gray-600">
                                {m.sourceNode || '-'} → {m.targetNode || '-'}
                              </td>
                              <td className="px-4 py-2 text-xs text-red-700">{m.failureReason || '-'}</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    )}
                  </div>
                </div>
              )}

              {detailTab === 'networks' && (
                data.networks.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No networks defined on this VM.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Name</th>
                        <th className="px-4 py-2.5 text-left">Type</th>
                        <th className="px-4 py-2.5 text-left">Multus NAD</th>
                        <th className="px-4 py-2.5 text-left">Bridge / VLAN</th>
                        <th className="px-4 py-2.5 text-left">IP Address</th>
                        <th className="px-4 py-2.5 text-left">MAC</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.networks.map((n) => (
                        <tr key={n.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{n.name}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{n.type}</td>
                          <td className="px-4 py-2.5 font-mono text-xs">
                            {n.multusNetworkName ? (
                              <span className={n.nadExists === false ? 'text-red-700 font-semibold' : 'text-gray-800'}>
                                {n.multusNetworkName}{n.nadExists === false ? ' (Missing!)' : ''}
                              </span>
                            ) : (
                              '-'
                            )}
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">
                            {n.bridge || '-'}
                            {n.vlanID !== undefined && n.vlanID !== null ? ` (VLAN ${n.vlanID})` : ''}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{n.ipAddress || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{n.mac || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'events' && (
                data.events.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No events associated with this VM.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Last Seen</th>
                        <th className="px-4 py-2.5 text-left">Type / Reason</th>
                        <th className="px-4 py-2.5 text-left">Object</th>
                        <th className="px-4 py-2.5 text-right">Count</th>
                        <th className="px-4 py-2.5 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.events.map((e, idx) => (
                        <tr key={idx}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-500 whitespace-nowrap">{e.lastTimestamp}</td>
                          <td className="px-4 py-2.5 text-xs whitespace-nowrap">
                            <span
                              className={`px-1.5 py-0.5 rounded font-medium mr-1.5 ${
                                e.type === 'Warning' ? 'bg-yellow-100 text-yellow-800' : 'bg-gray-100 text-gray-700'
                              }`}
                            >
                              {e.type}
                            </span>
                            <span className="font-medium text-gray-900">{e.reason}</span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700 whitespace-nowrap">
                            {e.involvedKind}/{e.involvedName}
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs">{e.count}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-700 break-words max-w-xl">{e.message}</td>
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

import React, { useState, useEffect, useRef } from 'react';
import {
  Search,
  Loader2,
  XCircle,
  Copy,
  Terminal,
  HardDrive,
  Box,
  Network,
  Bell,
  Cpu,
  Server,
  Share2,
  GitBranch,
  FileSearch,
  History,
  FileCode2,
} from 'lucide-react';
import {
  getDiagnosticsVMInventory,
  getDiagnosticsVM,
  getDiagnosticsVMMarkdown,
  getDiagnosticsVMApiUrl,
  type DiagnosticReport,
  type VMInspectorData,
} from '../../../api/client';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';
import { SearchableDropdown } from '../SearchableDropdown';
import type { VMSelection } from '../Diagnostics';
import type { LogScanSelection } from './LogScanner';
import type { ResourceHistorySelection } from '../ResourceHistory';
import { ResourceYamlLink, type ResourceYamlTarget } from '../ResourceYamlDrawer';
import { DiagnosticStatusBanner } from './DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from './DiagnosticFindingsPanel';
import { VMTopology } from './VMTopology';
import { extractApiError } from './utils';

interface VMInspectorProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  initialSelection?: VMSelection;
  onSelectionSync?: (selection: VMSelection) => void;
  onOpenMigration?: (selection: VMSelection) => void;
  onOpenStorage?: (volumeName?: string) => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onOpenDrain?: (node?: string) => void;
  onOpenResourceHistory?: (selection: ResourceHistorySelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

type VMDetailTab = 'topology' | 'storage' | 'pods' | 'networks' | 'events';

export const VMInspector: React.FC<VMInspectorProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
  initialSelection,
  onSelectionSync,
  onOpenMigration,
  onOpenStorage,
  onOpenLogs,
  onOpenDrain,
  onOpenResourceHistory,
  onViewResourceYaml,
}) => {
  const [namespace, setNamespace] = useState(initialSelection?.namespace || '');
  const [vmName, setVmName] = useState(initialSelection?.vmName || '');
  const [availableNamespaces, setAvailableNamespaces] = useState<string[]>([]);
  const [vmsByNamespace, setVmsByNamespace] = useState<Record<string, string[]>>({});
  const [loadingInventory, setLoadingInventory] = useState(false);
  const vmInputRef = useRef<HTMLInputElement | null>(null);
  const manualSkipKeyRef = useRef<string>('');

  const [report, setReport] = useState<DiagnosticReport<VMInspectorData> | null>(null);
  const [loading, setLoading] = useState(Boolean(initialSelection && selectedVersion));
  const [error, setError] = useState<string | null>(null);
  const [detailTab, setDetailTab] = useState<VMDetailTab>('topology');
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  useEffect(() => {
    if (!initialSelection || !selectedVersion) return;
    const key = `${selectedVersion}/${initialSelection.namespace}/${initialSelection.vmName}`;
    if (manualSkipKeyRef.current === key) {
      manualSkipKeyRef.current = '';
      return;
    }
    let cancelled = false;
    setNamespace(initialSelection.namespace);
    setVmName(initialSelection.vmName);
    setLoading(true);
    setError(null);
    getDiagnosticsVM(workspaceName, selectedVersion, initialSelection.namespace, initialSelection.vmName)
      .then((data) => { if (!cancelled) setReport(data); })
      .catch((err: unknown) => { if (!cancelled) setError(extractApiError(err, 'Failed to inspect VirtualMachine')); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [workspaceName, selectedVersion, initialSelection]);

  useEffect(() => {
    if (!selectedVersion) return;
    let cancelled = false;
    const load = async () => {
      setLoadingInventory(true);
      try {
        const inv = await getDiagnosticsVMInventory(workspaceName, selectedVersion);
        if (!cancelled) {
          setAvailableNamespaces(inv.namespaces || []);
          setVmsByNamespace(inv.vmsByNamespace || {});
        }
      } catch {
        if (!cancelled) {
          setAvailableNamespaces([]);
          setVmsByNamespace({});
        }
      } finally {
        if (!cancelled) {
          setLoadingInventory(false);
        }
      }
    };
    load();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, selectedVersion]);

  const availableVMs = namespace ? (vmsByNamespace[namespace] || []) : [];

  const handleInspect = async (e: React.FormEvent) => {
    e.preventDefault();
    const ns = namespace.trim();
    const vm = vmName.trim();
    if (!selectedVersion || !ns || !vm) return;

    manualSkipKeyRef.current = `${selectedVersion}/${ns}/${vm}`;
    onSelectionSync?.({ namespace: ns, vmName: vm });
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsVM(workspaceName, selectedVersion, ns, vm);
      setReport(data);
    } catch (err: unknown) {
      setError(extractApiError(err, 'Failed to inspect VirtualMachine'));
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

  const data = report?.data;
  const volumes = data?.volumes ?? [];
  const pods = data?.pods ?? [];
  const migrations = data?.migrations ?? [];
  const networks = data?.networks ?? [];
  const events = data?.events ?? [];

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

          <SearchableDropdown
            label="Namespace"
            value={namespace}
            onChange={(val) => {
              setNamespace(val);
              setVmName('');
              setReport(null);
            }}
            onSelect={() => {
              setTimeout(() => vmInputRef.current?.focus(), 0);
            }}
            options={availableNamespaces}
            loading={loadingInventory}
            disabled={loading}
            placeholder="Select namespace with VMs"
            emptyMessage="No namespaces with VirtualMachines found"
          />

          <SearchableDropdown
            label="VirtualMachine"
            value={vmName}
            onChange={(val) => { setVmName(val); setReport(null); }}
            options={availableVMs}
            loading={loadingInventory}
            disabled={loading || !namespace.trim()}
            placeholder={namespace ? 'Select or search VM' : 'Select a namespace first'}
            emptyMessage="No VirtualMachines in this namespace"
            inputRef={vmInputRef}
          />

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
          <div className="flex items-center justify-end gap-2 pt-2 border-t border-gray-100 flex-wrap">
            {data && onViewResourceYaml && (
              <>
                <button
                  type="button"
                  onClick={() =>
                    onViewResourceYaml({
                      resourceType: 'virtualmachine.kubevirt.io',
                      namespace: data.vm.namespace,
                      name: data.vm.name,
                      label: `VM ${data.vm.namespace}/${data.vm.name}`,
                    })
                  }
                  className="inline-flex items-center px-3 py-1.5 border border-indigo-200 text-xs font-medium rounded-md text-indigo-700 bg-indigo-50 hover:bg-indigo-100"
                >
                  <FileCode2 className="h-3.5 w-3.5 mr-1.5" />
                  View VM YAML
                </button>
                {data.vmi.exists && (
                  <button
                    type="button"
                    onClick={() =>
                      onViewResourceYaml({
                        resourceType: 'virtualmachineinstance.kubevirt.io',
                        namespace: data.vm.namespace,
                        name: data.vm.name,
                        label: `VMI ${data.vm.namespace}/${data.vm.name}`,
                      })
                    }
                    className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
                  >
                    <FileCode2 className="h-3.5 w-3.5 mr-1.5" />
                    View VMI YAML
                  </button>
                )}
              </>
            )}
            {data && migrations.length > 0 && onOpenMigration && (
              <button
                type="button"
                onClick={() => onOpenMigration({ namespace: data.vm.namespace, vmName: data.vm.name })}
                className="inline-flex items-center px-3 py-1.5 border border-indigo-200 text-xs font-medium rounded-md text-indigo-700 bg-indigo-50 hover:bg-indigo-100"
              >
                <GitBranch className="h-3.5 w-3.5 mr-1.5" />
                Check Live Migration →
              </button>
            )}
            {data && onOpenLogs && (
              <button
                type="button"
                onClick={() => onOpenLogs({ query: data.vm.name, scope: 'all' })}
                className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
              >
                <FileSearch className="h-3.5 w-3.5 mr-1.5" />
                Search Logs →
              </button>
            )}
            {data && onOpenResourceHistory && (
              <button
                type="button"
                onClick={() =>
                  onOpenResourceHistory({
                    namespace: data.vm.namespace,
                    resourceType: 'virtualmachine',
                    resourceName: data.vm.name,
                  })
                }
                className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
              >
                <History className="h-3.5 w-3.5 mr-1.5" />
                Compare Across Versions →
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
          <DiagnosticStatusBanner
            status={report.status}
            title={`${data.vm.namespace}/${data.vm.name}`}
            summary={report.summary}
            badges={
              <>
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
                {data.vm.evictionStrategy && (
                  <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                    Eviction: {data.vm.evictionStrategy}
                  </span>
                )}
                {data.kubeVirtConfig && (
                  <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                    CPU Model: {data.kubeVirtConfig.cpuModel || 'not set'}
                  </span>
                )}
              </>
            }
          />

          <DiagnosticFindingsPanel
            findings={report.findings}
            counts={report.counts}
            showCategory
          />

          {/* 360° Detail Tabs */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'topology', label: 'Topology', icon: Share2 },
                  { id: 'storage', label: `Storage Chain (${volumes.length})`, icon: HardDrive },
                  { id: 'pods', label: `Pods (${pods.length}) & Migrations (${migrations.length})`, icon: Box },
                  { id: 'networks', label: `Networks (${networks.length})`, icon: Network },
                  { id: 'events', label: `Events (${events.length})`, icon: Bell },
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
              {detailTab === 'topology' && (
                <VMTopology
                  data={data}
                  onOpenMigration={
                    onOpenMigration
                      ? () => onOpenMigration({ namespace: data.vm.namespace, vmName: data.vm.name })
                      : undefined
                  }
                  onOpenStorage={onOpenStorage}
                  onOpenLogs={onOpenLogs}
                  onOpenDrain={onOpenDrain}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}

              {detailTab === 'storage' && (
                volumes.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No volumes defined on this VM.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Disk</th>
                        <th className="px-4 py-2.5 text-left">Source</th>
                        <th className="px-4 py-2.5 text-left">PVC / Phase</th>
                        <th className="px-4 py-2.5 text-left">SC / VMImage</th>
                        <th className="px-4 py-2.5 text-left">Longhorn Volume</th>
                        <th className="px-4 py-2.5 text-left">State / Details</th>
                        <th className="px-4 py-2.5 text-left">Node / Replicas</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {volumes.map((v) => (
                        <tr key={v.diskName}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{v.diskName}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{v.sourceType}</td>
                          <td className="px-4 py-2.5 text-xs">
                            {v.pvcName ? (
                              <div className="flex items-center gap-1.5 flex-wrap">
                                <ResourceYamlLink
                                  target={{
                                    resourceType: 'pvc',
                                    namespace: data.vm.namespace,
                                    name: v.pvcName,
                                  }}
                                  onOpen={v.pvcPhase !== 'Missing' ? onViewResourceYaml : undefined}
                                  className="text-gray-900"
                                />
                                {v.capacity && <span className="text-gray-500 font-mono">({v.capacity})</span>}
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
                            <div>
                              {v.storageClass ? (
                                <ResourceYamlLink
                                  target={{ resourceType: 'storageclass', name: v.storageClass }}
                                  onOpen={onViewResourceYaml}
                                />
                              ) : (
                                '-'
                              )}
                            </div>
                            {v.vmImage && (
                              <div className="text-[11px] text-sky-700 mt-0.5 font-mono">
                                {v.vmImage.name ? (
                                  <ResourceYamlLink
                                    target={{
                                      resourceType: 'virtualmachineimages.harvesterhci.io',
                                      namespace: v.vmImage.namespace,
                                      name: v.vmImage.name,
                                      label: `VMImage ${v.vmImage.namespace}/${v.vmImage.name}`,
                                    }}
                                    onOpen={onViewResourceYaml}
                                    className="text-sky-700"
                                  >
                                    VMImage: {v.vmImage.namespace}/{v.vmImage.displayName || v.vmImage.name}
                                  </ResourceYamlLink>
                                ) : v.vmImage.backingImage ? (
                                  `backingImage: ${v.vmImage.backingImage}`
                                ) : (
                                  ''
                                )}
                              </div>
                            )}
                            {v.isThirdPartyCSI && (
                              <span className="inline-block mt-0.5 px-1.5 py-0.5 rounded bg-purple-100 text-purple-800 text-[10px] font-medium">
                                3rd-party CSI
                              </span>
                            )}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
                            <div>
                              {v.longhornVolumeName ? (
                                <ResourceYamlLink
                                  target={{
                                    resourceType: 'volumes.longhorn.io',
                                    namespace: 'longhorn-system',
                                    name: v.longhornVolumeName,
                                  }}
                                  onOpen={onViewResourceYaml}
                                />
                              ) : (
                                '-'
                              )}
                            </div>
                            {v.longhornVolumeName && (onOpenStorage || onOpenLogs) && (
                              <div className="flex items-center gap-2 mt-1 font-sans">
                                {onOpenStorage && (
                                  <button
                                    type="button"
                                    onClick={() => onOpenStorage(v.longhornVolumeName)}
                                    className="text-[11px] font-medium text-indigo-700 hover:underline"
                                  >
                                    Storage →
                                  </button>
                                )}
                                {onOpenLogs && (
                                  <button
                                    type="button"
                                    onClick={() => onOpenLogs({ query: v.longhornVolumeName!, scope: 'pods' })}
                                    className="text-[11px] font-medium text-indigo-700 hover:underline"
                                  >
                                    Logs →
                                  </button>
                                )}
                              </div>
                            )}
                          </td>
                          <td className="px-4 py-2.5 text-xs space-y-1">
                            <div>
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
                            </div>
                            {(v.accessMode || v.dataEngine || v.dataLocality || v.migratable !== undefined) && (
                              <div className="flex flex-wrap gap-1 text-[10px] font-mono text-gray-600">
                                {v.accessMode && <span className="px-1 bg-gray-100 rounded uppercase">{v.accessMode}</span>}
                                {v.dataEngine && <span className="px-1 bg-gray-100 rounded">{v.dataEngine}</span>}
                                {v.dataLocality && <span className="px-1 bg-gray-100 rounded">{v.dataLocality}</span>}
                                {v.migratable !== undefined && (
                                  <span className="px-1 bg-gray-100 rounded">mig:{String(v.migratable)}</span>
                                )}
                              </div>
                            )}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
                            <div>{v.currentNodeID || '-'}</div>
                            {v.replicas && v.replicas.length > 0 && (
                              <div className="space-y-1 mt-1">
                                {v.replicas.map((r) => (
                                  <div
                                    key={r.name}
                                    className={`px-1.5 py-0.5 rounded text-[10px] ${
                                      r.currentState.toLowerCase() === 'running' && !r.failedAt
                                        ? 'bg-emerald-50 text-emerald-800'
                                        : 'bg-red-50 text-red-800'
                                    }`}
                                  >
                                    <ResourceYamlLink
                                      target={{
                                        resourceType: 'replicas.longhorn.io',
                                        namespace: 'longhorn-system',
                                        name: r.name,
                                      }}
                                      onOpen={onViewResourceYaml}
                                      className="text-[10px]"
                                    >
                                      <span className="font-semibold">{r.nodeID || '?'}</span> ({r.currentState})
                                    </ResourceYamlLink>
                                    {r.dataPath && (
                                      <div className="text-[10px] opacity-80 break-all select-all">{r.dataPath}</div>
                                    )}
                                  </div>
                                ))}
                              </div>
                            )}
                          </td>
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
                    {pods.length === 0 ? (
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
                            {onOpenLogs && <th className="px-4 py-2 text-left">Actions</th>}
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-gray-100">
                          {pods.map((p) => (
                            <tr key={p.name}>
                              <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">
                                <ResourceYamlLink
                                  target={{ resourceType: 'pod', namespace: data.vm.namespace, name: p.name }}
                                  onOpen={onViewResourceYaml}
                                />
                              </td>
                              <td className="px-4 py-2 text-xs">{p.phase}{p.reason ? ` (${p.reason})` : ''}</td>
                              <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.readyCount}</td>
                              <td className="px-4 py-2 text-right font-mono text-xs">{p.restarts}</td>
                              <td className="px-4 py-2 font-mono text-xs text-gray-600">
                                {p.nodeName ? (
                                  <ResourceYamlLink
                                    target={{ resourceType: 'node', name: p.nodeName }}
                                    onOpen={onViewResourceYaml}
                                  />
                                ) : (
                                  '-'
                                )}
                              </td>
                              <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.podIP || '-'}</td>
                              {onOpenLogs && (
                                <td className="px-4 py-2">
                                  <button
                                    type="button"
                                    onClick={() => onOpenLogs({ query: p.name, scope: 'pods' })}
                                    className="text-xs font-medium text-indigo-700 hover:underline"
                                  >
                                    Logs →
                                  </button>
                                </td>
                              )}
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    )}
                  </div>

                  <div>
                    <div className="px-4 py-2 bg-gray-50 flex items-center justify-between gap-2">
                      <span className="text-xs font-semibold text-gray-700">Live Migrations (VMIM)</span>
                      {migrations.length > 0 && onOpenMigration && (
                        <button
                          type="button"
                          onClick={() => onOpenMigration({ namespace: data.vm.namespace, vmName: data.vm.name })}
                          className="inline-flex items-center text-xs font-medium text-indigo-700 hover:underline"
                        >
                          Check Live Migration →
                        </button>
                      )}
                    </div>
                    {migrations.length === 0 ? (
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
                          {migrations.map((m) => (
                            <tr key={m.name}>
                              <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">
                                <ResourceYamlLink
                                  target={{
                                    resourceType: 'virtualmachineinstancemigration.kubevirt.io',
                                    namespace: data.vm.namespace,
                                    name: m.name,
                                    label: `VMIM ${data.vm.namespace}/${m.name}`,
                                  }}
                                  onOpen={onViewResourceYaml}
                                />
                              </td>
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
                networks.length === 0 ? (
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
                      {networks.map((n) => (
                        <tr key={n.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{n.name}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{n.type}</td>
                          <td className="px-4 py-2.5 font-mono text-xs">
                            {n.multusNetworkName ? (
                              (() => {
                                const nadParts = n.multusNetworkName.includes('/')
                                  ? n.multusNetworkName.split('/', 2)
                                  : [data.vm.namespace, n.multusNetworkName];
                                const canViewNad =
                                  n.nadStatus !== 'not_collected' &&
                                  n.nadStatus !== 'missing' &&
                                  n.nadExists !== false;
                                return (
                                  <span
                                    className={
                                      n.nadStatus === 'not_collected'
                                        ? 'text-blue-700'
                                        : n.nadStatus === 'missing' || n.nadExists === false
                                        ? 'text-red-700 font-semibold'
                                        : 'text-gray-800'
                                    }
                                  >
                                    <ResourceYamlLink
                                      target={{
                                        resourceType: 'network-attachment-definitions.k8s.cni.cncf.io',
                                        namespace: nadParts[0],
                                        name: nadParts[1],
                                        label: `NAD ${nadParts[0]}/${nadParts[1]}`,
                                      }}
                                      onOpen={canViewNad ? onViewResourceYaml : undefined}
                                    >
                                      {n.multusNetworkName}
                                    </ResourceYamlLink>
                                    {n.nadStatus === 'not_collected'
                                      ? ' (Namespace not collected in bundle)'
                                      : n.nadStatus === 'missing' || n.nadExists === false
                                      ? ' (Missing!)'
                                      : ''}
                                  </span>
                                );
                              })()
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
                events.length === 0 ? (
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
                      {events.map((e, idx) => (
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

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
} from '../../../api';
import type { Version, VMSelection, LogScanSelection, ResourceHistorySelection } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';
import { SearchableDropdown } from '../../../components/SearchableDropdown';
import type { ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { DiagnosticStatusBanner } from '../shared/DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from '../shared/DiagnosticFindingsPanel';
import { extractApiError } from '../shared/utils';
import { VMTopology } from './topology';
import { VMStorageTab } from './VMStorageTab';
import { VMPodsTab } from './VMPodsTab';
import { VMNetworksTab } from './VMNetworksTab';
import { VMEventsTab } from './VMEventsTab';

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
                <VMStorageTab
                  vmNamespace={data.vm.namespace}
                  volumes={volumes}
                  onOpenStorage={onOpenStorage}
                  onOpenLogs={onOpenLogs}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}

              {detailTab === 'pods' && (
                <VMPodsTab
                  vmNamespace={data.vm.namespace}
                  vmName={data.vm.name}
                  pods={pods}
                  migrations={migrations}
                  onOpenMigration={onOpenMigration}
                  onOpenLogs={onOpenLogs}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}

              {detailTab === 'networks' && (
                <VMNetworksTab
                  vmNamespace={data.vm.namespace}
                  networks={networks}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}

              {detailTab === 'events' && <VMEventsTab events={events} />}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

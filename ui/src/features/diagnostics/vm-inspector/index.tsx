import React, { useState } from 'react';
import {
  XCircle,
  HardDrive,
  Box,
  Network,
  Bell,
  Cpu,
  Server,
  Share2,
} from 'lucide-react';
import type { Version, VMSelection, LogScanSelection, ResourceHistorySelection } from '../../../types';
import type { ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { DiagnosticStatusBanner } from '../shared/DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from '../shared/DiagnosticFindingsPanel';
import { useVMInspector } from './useVMInspector';
import { VMQueryBar } from './VMQueryBar';
import { VMTopology } from './topology';
import { VMStorageTab } from './VMStorageTab';
import { VMPodsTab } from './VMPodsTab';
import { VMNetworksTab } from './VMNetworksTab';
import { VMDevicesTab } from './VMDevicesTab';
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

type VMDetailTab = 'topology' | 'storage' | 'pods' | 'networks' | 'devices' | 'events';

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
  const [detailTab, setDetailTab] = useState<VMDetailTab>('topology');
  const {
    namespace,
    vmName,
    availableNamespaces,
    availableVMs,
    loadingInventory,
    report,
    loading,
    error,
    copyingMd,
    handleNamespaceChange,
    handleVmNameChange,
    handleInspect,
    handleCopyMarkdown,
    handleCopyCurl,
  } = useVMInspector({
    workspaceName,
    selectedVersion,
    initialSelection,
    onSelectionSync,
  });

  const data = report?.data;
  const volumes = data?.volumes ?? [];
  const pods = data?.pods ?? [];
  const migrations = data?.migrations ?? [];
  const networks = data?.networks ?? [];
  const hostDevices = data?.hostDevices ?? [];
  const events = data?.events ?? [];

  return (
    <div className="space-y-6">
      <VMQueryBar
        versions={versions}
        selectedVersion={selectedVersion}
        onVersionChange={onVersionChange}
        namespace={namespace}
        vmName={vmName}
        availableNamespaces={availableNamespaces}
        availableVMs={availableVMs}
        loadingInventory={loadingInventory}
        loading={loading}
        copyingMd={copyingMd}
        hasReport={Boolean(report)}
        data={data}
        onNamespaceChange={handleNamespaceChange}
        onVmNameChange={handleVmNameChange}
        onSubmit={handleInspect}
        onCopyMarkdown={handleCopyMarkdown}
        onCopyCurl={handleCopyCurl}
        onOpenMigration={onOpenMigration}
        onOpenLogs={onOpenLogs}
        onOpenResourceHistory={onOpenResourceHistory}
        onViewResourceYaml={onViewResourceYaml}
      />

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
                  {
                    id: 'pods',
                    label: `Pods (${pods.length}) & Migrations (${migrations.length})${data.scheduling?.length ? ' · Unscheduled' : ''}`,
                    icon: Box,
                  },
                  { id: 'networks', label: `Networks (${networks.length})`, icon: Network },
                  { id: 'devices', label: `Host Devices (${hostDevices.length})`, icon: Cpu },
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
                  scheduling={data.scheduling}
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

              {detailTab === 'devices' && (
                <VMDevicesTab
                  hostDevices={hostDevices}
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

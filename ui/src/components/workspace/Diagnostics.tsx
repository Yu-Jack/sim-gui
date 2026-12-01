import React, { useState } from 'react';
import { Activity, GitBranch, Monitor, HardDrive, ArrowUpCircle, Network, ShieldAlert, FileSearch } from 'lucide-react';
import type { Version } from '../../types';
import { ClusterOverview } from './diagnostics/ClusterOverview';
import { VMInspector } from './diagnostics/VMInspector';
import { StorageDiagnostics } from './diagnostics/StorageDiagnostics';
import { UpgradeDiagnostics } from './diagnostics/UpgradeDiagnostics';
import { NetworkDiagnostics } from './diagnostics/NetworkDiagnostics';
import { DrainDiagnostics } from './diagnostics/DrainDiagnostics';
import { LogScanner, type LogScanSelection } from './diagnostics/LogScanner';
import { LiveMigrationCheck } from './LiveMigrationCheck';
import type { ResourceHistorySelection } from './ResourceHistory';

type DiagnosticModule = 'overview' | 'vm' | 'storage' | 'upgrade' | 'network' | 'drain' | 'logs' | 'migration';

export interface VMSelection {
  namespace: string;
  vmName: string;
}

interface DiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  initialVMSelection?: VMSelection;
  onOpenResourceHistory?: (selection: ResourceHistorySelection) => void;
}

export const Diagnostics: React.FC<DiagnosticsProps> = ({
  workspaceName,
  versions,
  initialVMSelection,
  onOpenResourceHistory,
}) => {
  const [activeModule, setActiveModule] = useState<DiagnosticModule>(initialVMSelection ? 'vm' : 'overview');
  const [selectedVersion, setSelectedVersion] = useState<string>('');
  const [vmSelection, setVMSelection] = useState<VMSelection | undefined>(initialVMSelection);
  const [storageFilter, setStorageFilter] = useState<string | undefined>();
  const [logSelection, setLogSelection] = useState<LogScanSelection | undefined>();
  const [drainNode, setDrainNode] = useState<string | undefined>();
  const [navigationId, setNavigationId] = useState(0);
  const effectiveVersion = selectedVersion || (versions.length > 0 ? versions[versions.length - 1].id : '');

  const clearCrossTabState = () => {
    setVMSelection(undefined);
    setStorageFilter(undefined);
    setLogSelection(undefined);
    setDrainNode(undefined);
  };

  const changeVersion = (version: string) => {
    clearCrossTabState();
    setSelectedVersion(version);
  };
  const openVM = (module: 'vm' | 'migration', selection: VMSelection) => {
    clearCrossTabState();
    setVMSelection(selection);
    setNavigationId((id) => id + 1);
    setActiveModule(module);
  };
  const openStorage = (filter?: string) => {
    clearCrossTabState();
    setStorageFilter(filter);
    setNavigationId((id) => id + 1);
    setActiveModule('storage');
  };
  const openLogs = (selection: LogScanSelection) => {
    clearCrossTabState();
    setLogSelection(selection);
    setNavigationId((id) => id + 1);
    setActiveModule('logs');
  };
  const openDrain = (node?: string) => {
    clearCrossTabState();
    setDrainNode(node);
    setNavigationId((id) => id + 1);
    setActiveModule('drain');
  };

  const modules: {
    id: DiagnosticModule;
    label: string;
    icon: React.ElementType;
    planned?: boolean;
  }[] = [
    { id: 'overview', label: 'Cluster Overview', icon: Activity },
    { id: 'upgrade', label: 'Upgrade', icon: ArrowUpCircle },
    { id: 'drain', label: 'Drain Blockers', icon: ShieldAlert },
    { id: 'vm', label: 'VM Inspector', icon: Monitor },
    { id: 'migration', label: 'Live Migration', icon: GitBranch },
    { id: 'storage', label: 'Storage / Longhorn', icon: HardDrive },
    { id: 'network', label: 'Network / VLAN', icon: Network },
    { id: 'logs', label: 'Log Scanner', icon: FileSearch },
  ];

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2 border-b border-gray-200 pb-3">
        {modules.map((m) => {
          const Icon = m.icon;
          const active = activeModule === m.id;
          return (
            <button
              key={m.id}
              onClick={() => { if (!active) { clearCrossTabState(); setActiveModule(m.id); } }}
              className={`inline-flex items-center px-3 py-1.5 rounded-md text-sm font-medium transition-colors ${
                active
                  ? 'bg-indigo-600 text-white shadow-sm'
                  : 'bg-gray-100 text-gray-700 hover:bg-gray-200'
              }`}
            >
              <Icon className="h-4 w-4 mr-1.5" />
              {m.label}
              {m.planned && (
                <span
                  className={`ml-1.5 text-[10px] px-1.5 py-0.5 rounded uppercase ${
                    active ? 'bg-indigo-500 text-indigo-100' : 'bg-gray-200 text-gray-500'
                  }`}
                >
                  Soon
                </span>
              )}
            </button>
          );
        })}
      </div>

      {activeModule === 'overview' && (
        <ClusterOverview
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          onOpenVM={(selection) => openVM('vm', selection)}
        />
      )}

      {activeModule === 'vm' && (
        <VMInspector
          key={`${effectiveVersion}-${navigationId}`}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialSelection={vmSelection}
          onOpenMigration={(selection) => openVM('migration', selection)}
          onOpenStorage={(volumeName) => openStorage(volumeName)}
          onOpenLogs={(selection) => openLogs(selection)}
          onOpenDrain={(node) => openDrain(node)}
          onOpenResourceHistory={onOpenResourceHistory}
        />
      )}

      {activeModule === 'storage' && (
        <StorageDiagnostics
          key={`${effectiveVersion}-${navigationId}`}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialFilter={storageFilter}
          onOpenVM={(selection) => openVM('vm', selection)}
        />
      )}

      {activeModule === 'upgrade' && (
        <UpgradeDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          onOpenDrain={() => openDrain()}
        />
      )}

      {activeModule === 'network' && (
        <NetworkDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
        />
      )}

      {activeModule === 'drain' && (
        <DrainDiagnostics
          key={`${effectiveVersion}-${navigationId}`}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialNode={drainNode}
          onOpenVM={(selection) => openVM('vm', selection)}
          onOpenMigration={(selection) => openVM('migration', selection)}
          onOpenStorage={(volumeName) => openStorage(volumeName)}
        />
      )}

      {activeModule === 'logs' && (
        <LogScanner
          key={`${effectiveVersion}-${navigationId}`}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialSelection={logSelection}
        />
      )}

      {activeModule === 'migration' && (
        <LiveMigrationCheck
          key={`${effectiveVersion}-${navigationId}`}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialSelection={vmSelection}
          onOpenVM={(selection) => openVM('vm', selection)}
        />
      )}
    </div>
  );
};

import React, { useState } from 'react';
import { Activity, GitBranch, Monitor, HardDrive, ArrowUpCircle, Network, ShieldAlert, FileSearch } from 'lucide-react';
import type { Version } from '../../types';
import { ClusterOverview } from './diagnostics/ClusterOverview';
import { VMInspector } from './diagnostics/VMInspector';
import { StorageDiagnostics } from './diagnostics/StorageDiagnostics';
import { UpgradeDiagnostics } from './diagnostics/UpgradeDiagnostics';
import { NetworkDiagnostics } from './diagnostics/NetworkDiagnostics';
import { DrainDiagnostics } from './diagnostics/DrainDiagnostics';
import { LogScanner } from './diagnostics/LogScanner';
import { LiveMigrationCheck } from './LiveMigrationCheck';

type DiagnosticModule = 'overview' | 'vm' | 'storage' | 'upgrade' | 'network' | 'drain' | 'logs' | 'migration';

export interface VMSelection {
  namespace: string;
  vmName: string;
}

interface DiagnosticsProps {
  workspaceName: string;
  versions: Version[];
}

export const Diagnostics: React.FC<DiagnosticsProps> = ({ workspaceName, versions }) => {
  const [activeModule, setActiveModule] = useState<DiagnosticModule>('overview');
  const [selectedVersion, setSelectedVersion] = useState<string>('');
  const [vmSelection, setVMSelection] = useState<VMSelection | undefined>();
  const [navigationId, setNavigationId] = useState(0);
  const effectiveVersion = selectedVersion || (versions.length > 0 ? versions[versions.length - 1].id : '');

  const changeVersion = (version: string) => {
    setVMSelection(undefined);
    setSelectedVersion(version);
  };
  const openVM = (module: 'vm' | 'migration', selection: VMSelection) => {
    setVMSelection(selection);
    setNavigationId((id) => id + 1);
    setActiveModule(module);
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
              onClick={() => { if (!active) { setVMSelection(undefined); setActiveModule(m.id); } }}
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
        />
      )}

      {activeModule === 'storage' && (
        <StorageDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
        />
      )}

      {activeModule === 'upgrade' && (
        <UpgradeDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          onOpenDrain={() => setActiveModule('drain')}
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
          key={effectiveVersion}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          onOpenVM={(selection) => openVM('vm', selection)}
          onOpenMigration={(selection) => openVM('migration', selection)}
          onOpenStorage={() => { setVMSelection(undefined); setActiveModule('storage'); }}
        />
      )}

      {activeModule === 'logs' && (
        <LogScanner
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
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

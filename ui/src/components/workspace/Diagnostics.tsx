import React, { useState } from 'react';
import { Activity, GitBranch, Monitor, HardDrive, ArrowUpCircle, Network } from 'lucide-react';
import type { Version } from '../../types';
import { ClusterOverview } from './diagnostics/ClusterOverview';
import { VMInspector } from './diagnostics/VMInspector';
import { StorageDiagnostics } from './diagnostics/StorageDiagnostics';
import { UpgradeDiagnostics } from './diagnostics/UpgradeDiagnostics';
import { LiveMigrationCheck } from './LiveMigrationCheck';

type DiagnosticModule = 'overview' | 'migration' | 'vm' | 'storage' | 'upgrade' | 'network';

interface DiagnosticsProps {
  workspaceName: string;
  versions: Version[];
}

export const Diagnostics: React.FC<DiagnosticsProps> = ({ workspaceName, versions }) => {
  const [activeModule, setActiveModule] = useState<DiagnosticModule>('overview');
  const [selectedVersion, setSelectedVersion] = useState<string>('');
  const effectiveVersion = selectedVersion || (versions.length > 0 ? versions[versions.length - 1].id : '');

  const modules: {
    id: DiagnosticModule;
    label: string;
    icon: React.ElementType;
    planned?: boolean;
  }[] = [
    { id: 'overview', label: 'Cluster Overview', icon: Activity },
    { id: 'vm', label: 'VM Inspector', icon: Monitor },
    { id: 'storage', label: 'Storage / Longhorn', icon: HardDrive },
    { id: 'upgrade', label: 'Upgrade', icon: ArrowUpCircle },
    { id: 'migration', label: 'Live Migration', icon: GitBranch },
    { id: 'network', label: 'Network / VLAN', icon: Network, planned: true },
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
              onClick={() => setActiveModule(m.id)}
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
          onVersionChange={setSelectedVersion}
        />
      )}

      {activeModule === 'vm' && (
        <VMInspector
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={setSelectedVersion}
        />
      )}

      {activeModule === 'storage' && (
        <StorageDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={setSelectedVersion}
        />
      )}

      {activeModule === 'upgrade' && (
        <UpgradeDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={setSelectedVersion}
        />
      )}

      {activeModule === 'migration' && (
        <LiveMigrationCheck workspaceName={workspaceName} versions={versions} />
      )}

      {activeModule === 'network' && (
        <div className="bg-white rounded-lg border border-dashed border-gray-300 p-8 text-center">
          <p className="text-sm font-medium text-gray-900">
            {modules.find((m) => m.id === activeModule)?.label} module is next in the Diagnostics Suite roadmap.
          </p>
          <p className="text-xs text-gray-500 mt-1">
            Use Cluster Overview and Live Migration today, or inspect the planned API schema at{' '}
            <code className="bg-gray-100 px-1.5 py-0.5 rounded">GET /api/diagnostics/schema</code>.
          </p>
        </div>
      )}
    </div>
  );
};

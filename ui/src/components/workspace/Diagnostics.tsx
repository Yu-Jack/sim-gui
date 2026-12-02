import React, { useMemo, useState } from 'react';
import { useSearchParams } from 'react-router-dom';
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
import type { NodeExplorerSelection } from './NodeExplorer';
import { ResourceYamlDrawer, type ResourceYamlTarget } from './ResourceYamlDrawer';

type DiagnosticModule = 'overview' | 'vm' | 'storage' | 'upgrade' | 'network' | 'drain' | 'logs' | 'migration';

const VALID_MODULES = new Set<DiagnosticModule>([
  'overview',
  'upgrade',
  'drain',
  'vm',
  'migration',
  'storage',
  'network',
  'logs',
]);

export interface VMSelection {
  namespace: string;
  vmName: string;
}

interface DiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  onOpenResourceHistory?: (selection: ResourceHistorySelection) => void;
  onOpenInNodeExplorer?: (selection: NodeExplorerSelection) => void;
}

export const Diagnostics: React.FC<DiagnosticsProps> = ({
  workspaceName,
  versions,
  onOpenResourceHistory,
  onOpenInNodeExplorer,
}) => {
  const [searchParams, setSearchParams] = useSearchParams();
  const [yamlTarget, setYamlTarget] = useState<ResourceYamlTarget | null>(null);

  const rawModule = searchParams.get('module') as DiagnosticModule | null;
  const activeModule: DiagnosticModule = rawModule && VALID_MODULES.has(rawModule) ? rawModule : 'overview';
  const urlVersion = searchParams.get('version') || '';
  const effectiveVersion = urlVersion || (versions.length > 0 ? versions[versions.length - 1].id : '');

  const nsParam = searchParams.get('ns') || '';
  const vmParam = searchParams.get('vm') || '';
  const vmSelection: VMSelection | undefined = useMemo(
    () =>
      (activeModule === 'vm' || activeModule === 'migration') && nsParam && vmParam
        ? { namespace: nsParam, vmName: vmParam }
        : undefined,
    [activeModule, nsParam, vmParam]
  );

  const storageFilter = activeModule === 'storage' ? searchParams.get('filter') || undefined : undefined;
  const drainNode = activeModule === 'drain' ? searchParams.get('node') || undefined : undefined;

  const logQueryParam = searchParams.get('q') || '';
  const logScopeParam = searchParams.get('scope') as 'nodes' | 'pods' | 'all' | null;
  const logNodeParam = searchParams.get('node') || '';
  const logSelection: LogScanSelection | undefined = useMemo(
    () =>
      activeModule === 'logs' && logQueryParam
        ? {
            query: logQueryParam,
            scope: logScopeParam === 'nodes' || logScopeParam === 'pods' || logScopeParam === 'all' ? logScopeParam : 'all',
            node: logNodeParam || undefined,
          }
        : undefined,
    [activeModule, logQueryParam, logScopeParam, logNodeParam]
  );

  const buildBaseParams = (module: DiagnosticModule, version = effectiveVersion) => {
    const next = new URLSearchParams();
    next.set('tab', 'diagnostics');
    next.set('module', module);
    if (version) {
      next.set('version', version);
    }
    return next;
  };

  const changeVersion = (version: string) => {
    setSearchParams(buildBaseParams(activeModule, version));
  };

  const selectModule = (module: DiagnosticModule) => {
    if (module === activeModule) return;
    setSearchParams(buildBaseParams(module));
  };

  const openVM = (module: 'vm' | 'migration', selection: VMSelection) => {
    const next = buildBaseParams(module);
    next.set('ns', selection.namespace);
    next.set('vm', selection.vmName);
    setSearchParams(next);
  };

  const syncVMParams = (module: 'vm' | 'migration', selection: VMSelection) => {
    const next = buildBaseParams(module);
    next.set('ns', selection.namespace);
    next.set('vm', selection.vmName);
    setSearchParams(next, { replace: true });
  };

  const openStorage = (filter?: string) => {
    const next = buildBaseParams('storage');
    if (filter) {
      next.set('filter', filter);
    }
    setSearchParams(next);
  };

  const openLogs = (selection: LogScanSelection) => {
    const next = buildBaseParams('logs');
    next.set('q', selection.query);
    if (selection.scope) next.set('scope', selection.scope);
    if (selection.node) next.set('node', selection.node);
    setSearchParams(next);
  };

  const syncLogParams = (selection: LogScanSelection) => {
    const next = buildBaseParams('logs');
    if (selection.query) next.set('q', selection.query);
    if (selection.scope) next.set('scope', selection.scope);
    if (selection.node) next.set('node', selection.node);
    setSearchParams(next, { replace: true });
  };

  const openDrain = (node?: string) => {
    const next = buildBaseParams('drain');
    if (node) {
      next.set('node', node);
    }
    setSearchParams(next);
  };

  const syncDrainNode = (node?: string) => {
    const next = buildBaseParams('drain');
    if (node) {
      next.set('node', node);
    }
    setSearchParams(next, { replace: true });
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
              onClick={() => selectModule(m.id)}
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
          onViewResourceYaml={setYamlTarget}
        />
      )}

      {activeModule === 'vm' && (
        <VMInspector
          key={effectiveVersion}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialSelection={vmSelection}
          onSelectionSync={(selection) => syncVMParams('vm', selection)}
          onOpenMigration={(selection) => openVM('migration', selection)}
          onOpenStorage={(volumeName) => openStorage(volumeName)}
          onOpenLogs={(selection) => openLogs(selection)}
          onOpenDrain={(node) => openDrain(node)}
          onOpenResourceHistory={onOpenResourceHistory}
          onViewResourceYaml={setYamlTarget}
        />
      )}

      {activeModule === 'storage' && (
        <StorageDiagnostics
          key={`${effectiveVersion}-${storageFilter || ''}`}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialFilter={storageFilter}
          onOpenVM={(selection) => openVM('vm', selection)}
          onViewResourceYaml={setYamlTarget}
        />
      )}

      {activeModule === 'upgrade' && (
        <UpgradeDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          onOpenDrain={() => openDrain()}
          onViewResourceYaml={setYamlTarget}
        />
      )}

      {activeModule === 'network' && (
        <NetworkDiagnostics
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          onViewResourceYaml={setYamlTarget}
        />
      )}

      {activeModule === 'drain' && (
        <DrainDiagnostics
          key={effectiveVersion}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialNode={drainNode}
          onNodeChange={syncDrainNode}
          onOpenVM={(selection) => openVM('vm', selection)}
          onOpenMigration={(selection) => openVM('migration', selection)}
          onOpenStorage={(volumeName) => openStorage(volumeName)}
          onViewResourceYaml={setYamlTarget}
        />
      )}

      {activeModule === 'logs' && (
        <LogScanner
          key={effectiveVersion}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialSelection={logSelection}
          onSearchSync={syncLogParams}
          onOpenInNodeExplorer={onOpenInNodeExplorer}
        />
      )}

      {activeModule === 'migration' && (
        <LiveMigrationCheck
          key={effectiveVersion}
          workspaceName={workspaceName}
          versions={versions}
          selectedVersion={effectiveVersion}
          onVersionChange={changeVersion}
          initialSelection={vmSelection}
          onSelectionSync={(selection) => syncVMParams('migration', selection)}
          onOpenVM={(selection) => openVM('vm', selection)}
        />
      )}

      {yamlTarget && effectiveVersion && (
        <ResourceYamlDrawer
          workspaceName={workspaceName}
          versionID={effectiveVersion}
          target={yamlTarget}
          onClose={() => setYamlTarget(null)}
          onCompareAcrossVersions={onOpenResourceHistory}
        />
      )}
    </div>
  );
};

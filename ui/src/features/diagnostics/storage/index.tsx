import React, { useState } from 'react';
import { Loader2, XCircle, Search, X } from 'lucide-react';
import {
  getDiagnosticsStorage,
  getDiagnosticsStorageMarkdown,
  getDiagnosticsStorageApiUrl,
} from '../../../api';
import type { Version, VMSelection } from '../../../types';
import { DiagnosticToolbar } from '../shared/DiagnosticToolbar';
import { DiagnosticStatusBanner } from '../shared/DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from '../shared/DiagnosticFindingsPanel';
import { useAutoDiagnostic } from '../shared/utils';
import type { ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { StorageSummaryCards, type StorageDetailTab } from './StorageSummaryCards';
import { StorageVolumesTab } from './StorageVolumesTab';
import { StorageDisksTab } from './StorageDisksTab';
import { StorageReplicasTab } from './StorageReplicasTab';
import { StoragePVCsTab } from './StoragePVCsTab';

interface StorageDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  initialFilter?: string;
  onOpenVM?: (selection: VMSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const StorageDiagnostics: React.FC<StorageDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
  initialFilter,
  onOpenVM,
  onViewResourceYaml,
}) => {
  const { report, loading, error, reload } = useAutoDiagnostic(
    workspaceName,
    selectedVersion,
    getDiagnosticsStorage,
    'Failed to run storage diagnostics'
  );
  const [detailTab, setDetailTab] = useState<StorageDetailTab>('volumes');
  const [onlyUnhealthyVols, setOnlyUnhealthyVols] = useState(false);
  const [volumeQuery, setVolumeQuery] = useState(initialFilter || '');

  const data = report?.data;
  const allDisks = (data?.nodes || []).flatMap((n) => n.disks);
  const normalizedQuery = volumeQuery.trim().toLowerCase();
  const displayedVolumes = (data?.volumes || []).filter((v) => {
    if (
      onlyUnhealthyVols &&
      v.robustness.toLowerCase() !== 'faulted' &&
      v.robustness.toLowerCase() !== 'degraded'
    ) {
      return false;
    }
    if (!normalizedQuery) return true;
    return (
      v.name.toLowerCase().includes(normalizedQuery) ||
      (v.pvcName || '').toLowerCase().includes(normalizedQuery) ||
      (v.pvcNamespace || '').toLowerCase().includes(normalizedQuery) ||
      (v.currentNodeID || '').toLowerCase().includes(normalizedQuery) ||
      (v.vmName || '').toLowerCase().includes(normalizedQuery) ||
      (v.vmNamespace || '').toLowerCase().includes(normalizedQuery)
    );
  });

  return (
    <div className="space-y-6">
      <DiagnosticToolbar
        versions={versions}
        selectedVersion={selectedVersion}
        onVersionChange={onVersionChange}
        onRun={reload}
        runLabel="Run Storage Check"
        loading={loading}
        fetchMarkdown={() => getDiagnosticsStorageMarkdown(workspaceName, selectedVersion)}
        apiUrl={getDiagnosticsStorageApiUrl(workspaceName, selectedVersion, 'markdown')}
        markdownSuccessMessage="Copied Storage Diagnostics Markdown to clipboard!"
        curlSuccessMessage="Copied Storage Diagnostics API cURL to clipboard!"
      />

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to run storage diagnostics</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Inspecting Longhorn nodes, disks, volumes, replicas, and PVCs...</p>
        </div>
      )}

      {report && data && (
        <>
          <DiagnosticStatusBanner
            status={report.status}
            title={`STORAGE STATUS: ${report.status.toUpperCase()}`}
            summary={report.summary}
          />

          <StorageSummaryCards
            summary={data.summary}
            activeTab={detailTab}
            onSelectTab={setDetailTab}
          />

          <DiagnosticFindingsPanel
            findings={report.findings}
            counts={report.counts}
          />

          {/* Detail Tables */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex items-center justify-between flex-wrap gap-2">
              <div className="flex overflow-x-auto gap-6">
                {(
                  [
                    { id: 'volumes', label: `Volumes (${data.volumes.length})` },
                    { id: 'disks', label: `Node Disks (${allDisks.length})` },
                    { id: 'replicas', label: `Failed Replicas (${data.failedReplicas.length})` },
                    { id: 'pvcs', label: `Unbound PVCs (${data.unboundPVCs.length})` },
                  ] as { id: StorageDetailTab; label: string }[]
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

              {detailTab === 'volumes' && (
                <div className="flex items-center gap-3 py-2 flex-wrap">
                  <div className="relative">
                    <Search className="h-3.5 w-3.5 text-gray-400 absolute left-2.5 top-1/2 -translate-y-1/2 pointer-events-none" />
                    <input
                      type="text"
                      value={volumeQuery}
                      onChange={(e) => setVolumeQuery(e.target.value)}
                      placeholder="Filter volume, PVC, VM, node..."
                      className="pl-8 pr-7 py-1 text-xs rounded-md border border-gray-300 bg-white focus:border-indigo-500 focus:ring-indigo-500 w-56"
                    />
                    {volumeQuery && (
                      <button
                        type="button"
                        onClick={() => setVolumeQuery('')}
                        className="absolute right-2 top-1/2 -translate-y-1/2 text-gray-400 hover:text-gray-600"
                        title="Clear filter"
                      >
                        <X className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                  <label className="inline-flex items-center gap-1.5 text-xs text-gray-600 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={onlyUnhealthyVols}
                      onChange={(e) => setOnlyUnhealthyVols(e.target.checked)}
                      className="rounded border-gray-300 text-indigo-600 focus:ring-indigo-500"
                    />
                    Only degraded / faulted
                  </label>
                </div>
              )}
            </div>

            <div className="overflow-x-auto">
              {detailTab === 'volumes' && (
                <StorageVolumesTab
                  volumes={displayedVolumes}
                  onOpenVM={onOpenVM}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'disks' && (
                <StorageDisksTab disks={allDisks} onViewResourceYaml={onViewResourceYaml} />
              )}
              {detailTab === 'replicas' && (
                <StorageReplicasTab
                  replicas={data.failedReplicas}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'pvcs' && <StoragePVCsTab pvcs={data.unboundPVCs} />}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

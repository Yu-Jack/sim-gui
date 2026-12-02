import React, { useState } from 'react';
import {
  Loader2,
  XCircle,
  HardDrive,
  Server,
  Layers,
  Database,
  Search,
  X,
} from 'lucide-react';
import {
  getDiagnosticsStorage,
  getDiagnosticsStorageMarkdown,
  getDiagnosticsStorageApiUrl,
} from '../../../api/client';
import type { Version } from '../../../types';
import { DiagnosticToolbar } from './DiagnosticToolbar';
import { DiagnosticStatusBanner } from './DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from './DiagnosticFindingsPanel';
import { useAutoDiagnostic } from './utils';
import type { VMSelection } from '../Diagnostics';
import { ResourceYamlLink, type ResourceYamlTarget } from '../ResourceYamlDrawer';

interface StorageDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  initialFilter?: string;
  onOpenVM?: (selection: VMSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

type StorageDetailTab = 'volumes' | 'disks' | 'replicas' | 'pvcs';

const formatBytes = (bytes: number): string => {
  if (!bytes || bytes <= 0) return '-';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(1)} ${units[idx]}`;
};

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

          {/* KPI Cards */}
          <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
            <button
              onClick={() => setDetailTab('disks')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'disks' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Longhorn Nodes / Disks</span>
                <Server className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">
                  {data.summary.longhornNodesReady}/{data.summary.longhornNodesTotal}
                </span>
                <span className="text-xs text-gray-500">nodes ready</span>
              </div>
              {data.summary.disksUnhealthy > 0 && (
                <p className="text-xs text-red-600 mt-1">{data.summary.disksUnhealthy} disk(s) unhealthy/full</p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('volumes')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'volumes' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Longhorn Volumes</span>
                <HardDrive className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">{data.summary.volumesTotal}</span>
                <span className="text-xs text-green-700">{data.summary.volumesHealthy} healthy</span>
              </div>
              {(data.summary.volumesFaulted > 0 || data.summary.volumesDegraded > 0) && (
                <p className="text-xs text-red-600 mt-1">
                  {data.summary.volumesFaulted} faulted · {data.summary.volumesDegraded} degraded
                </p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('replicas')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'replicas' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Failed Replicas</span>
                <Layers className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.replicasFailed > 0 ? 'text-red-600' : 'text-gray-900'}`}>
                  {data.summary.replicasFailed}
                </span>
                <span className="text-xs text-gray-500">/ {data.summary.replicasTotal} total</span>
              </div>
            </button>

            <button
              onClick={() => setDetailTab('pvcs')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
                detailTab === 'pvcs' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Unbound PVCs</span>
                <Database className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.pvcsUnbound > 0 ? 'text-yellow-700' : 'text-gray-900'}`}>
                  {data.summary.pvcsUnbound}
                </span>
                <span className="text-xs text-gray-500">/ {data.summary.pvcsTotal} total</span>
              </div>
            </button>
          </div>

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
                displayedVolumes.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Longhorn volumes match this filter.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Volume</th>
                        <th className="px-4 py-2.5 text-left">State</th>
                        <th className="px-4 py-2.5 text-left">Robustness</th>
                        <th className="px-4 py-2.5 text-left">Replicas (Run/Spec)</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {displayedVolumes.map((v) => (
                        <tr key={v.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{
                                resourceType: 'volumes.longhorn.io',
                                namespace: 'longhorn-system',
                                name: v.name,
                              }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{v.state}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span
                              className={`px-2 py-0.5 rounded font-medium ${
                                v.robustness.toLowerCase() === 'healthy'
                                  ? 'bg-green-100 text-green-800'
                                  : v.robustness.toLowerCase() === 'faulted'
                                  ? 'bg-red-100 text-red-800'
                                  : v.robustness.toLowerCase() === 'degraded'
                                  ? 'bg-yellow-100 text-yellow-800'
                                  : 'bg-gray-100 text-gray-700'
                              }`}
                            >
                              {v.robustness || '-'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
                            {v.runningReplicas}/{v.numberOfReplicas}
                            {v.failedReplicas > 0 && (
                              <span className="ml-1 text-red-600">({v.failedReplicas} failed)</span>
                            )}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{v.currentNodeID || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
                            {v.pvcName ? (
                              <ResourceYamlLink
                                target={{
                                  resourceType: 'pvc',
                                  namespace: v.pvcNamespace || 'default',
                                  name: v.pvcName,
                                }}
                                onOpen={onViewResourceYaml}
                              >
                                {v.pvcNamespace}/{v.pvcName}
                              </ResourceYamlLink>
                            ) : (
                              '-'
                            )}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs">
                            {v.vmName ? (
                              onOpenVM ? (
                                <button
                                  type="button"
                                  onClick={() =>
                                    onOpenVM({
                                      namespace: v.vmNamespace || v.pvcNamespace || 'default',
                                      vmName: v.vmName!,
                                    })
                                  }
                                  className="text-indigo-700 hover:underline text-left"
                                >
                                  {v.vmNamespace}/{v.vmName} →
                                </button>
                              ) : (
                                `${v.vmNamespace}/${v.vmName}`
                              )
                            ) : (
                              <span className="text-gray-400">-</span>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'disks' && (
                allDisks.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Longhorn node disks found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">Disk / Path</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Available / Max</th>
                        <th className="px-4 py-2.5 text-right">Used %</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {allDisks.map((d) => (
                        <tr key={`${d.nodeName}/${d.diskName}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{
                                resourceType: 'nodes.longhorn.io',
                                namespace: 'longhorn-system',
                                name: d.nodeName,
                                label: `Longhorn Node ${d.nodeName}`,
                              }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-4 py-2.5 text-xs">
                            <div className="font-mono text-gray-900">{d.diskName}</div>
                            <div className="text-gray-500 font-mono text-[11px]">{d.path}</div>
                          </td>
                          <td className="px-4 py-2.5 text-xs space-x-1">
                            <span className={`px-2 py-0.5 rounded font-medium ${d.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {d.ready ? 'Ready' : 'NotReady'}
                            </span>
                            <span className={`px-2 py-0.5 rounded font-medium ${d.schedulable ? 'bg-blue-100 text-blue-800' : 'bg-yellow-100 text-yellow-800'}`}>
                              {d.schedulable ? 'Schedulable' : 'Unschedulable'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
                            {formatBytes(d.storageAvailable)} / {formatBytes(d.storageMaximum)}
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs font-semibold">
                            <span className={d.usedPercent >= 95 ? 'text-red-600' : d.usedPercent >= 85 ? 'text-yellow-700' : 'text-gray-800'}>
                              {d.usedPercent.toFixed(1)}%
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'replicas' && (
                data.failedReplicas.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No failed Longhorn replicas.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Replica</th>
                        <th className="px-4 py-2.5 text-left">Volume</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">Desire → Current</th>
                        <th className="px-4 py-2.5 text-left">Instance Manager</th>
                        <th className="px-4 py-2.5 text-left">Failed At</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.failedReplicas.map((r) => (
                        <tr key={r.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{
                                resourceType: 'replicas.longhorn.io',
                                namespace: 'longhorn-system',
                                name: r.name,
                              }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{r.volumeName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{r.nodeID || '-'}</td>
                          <td className="px-4 py-2.5 text-xs text-red-700 font-medium">
                            {r.desireState ? `${r.desireState} → ` : ''}{r.currentState}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{r.instanceManagerName || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-500">{r.failedAt || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'pvcs' && (
                data.unboundPVCs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">All PVCs are Bound.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                        <th className="px-4 py-2.5 text-left">Phase</th>
                        <th className="px-4 py-2.5 text-left">StorageClass</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unboundPVCs.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.namespace}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.name}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">{p.phase}</span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.storageClass || '-'}</td>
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

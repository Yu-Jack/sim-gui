import React, { useState, useRef, useCallback } from 'react';
import { Loader2, XCircle, X } from 'lucide-react';
import {
  getDiagnosticsDrain,
  getDiagnosticsDrainMarkdown,
  getDiagnosticsDrainApiUrl,
} from '../../../api';
import type { Version, VMSelection } from '../../../types';
import { DiagnosticToolbar } from '../shared/DiagnosticToolbar';
import { DiagnosticStatusBanner } from '../shared/DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from '../shared/DiagnosticFindingsPanel';
import { useAutoDiagnostic } from '../shared/utils';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface DrainDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  initialNode?: string;
  onNodeChange?: (node?: string) => void;
  onOpenVM: (selection: VMSelection) => void;
  onOpenMigration: (selection: VMSelection) => void;
  onOpenStorage: (volumeName?: string) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

type DrainDetailTab = 'blockers' | 'pdbs' | 'migrations' | 'pods' | 'nodes';

export const DrainDiagnostics: React.FC<DrainDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
  initialNode,
  onNodeChange,
  onOpenVM,
  onOpenMigration,
  onOpenStorage,
  onViewResourceYaml,
}) => {
  const targetNode = initialNode || '';
  const fetchDrain = useCallback(
    (ws: string, ver: string) => getDiagnosticsDrain(ws, ver, targetNode || undefined),
    [targetNode]
  );
  const { report, loading, error, reload } = useAutoDiagnostic(
    workspaceName,
    selectedVersion,
    fetchDrain,
    'Failed to run drain diagnostics'
  );
  const [selectedTab, setDetailTab] = useState<DrainDetailTab | null>(null);
  const detailRef = useRef<HTMLDivElement | null>(null);

  const data = report?.data;
  const detailTab = selectedTab ?? (data?.lastReplicaBlockers.length ? 'blockers' :
    data?.stuckMigrations.length ? 'migrations' : data?.blockingPDBs.length ? 'pdbs' :
    data?.unevictedPods.length ? 'pods' : 'nodes');
  const vmActions = (namespace: string, vmName: string) => vmName ? (
    <span className="inline-flex flex-wrap gap-2 mt-2">
      <button type="button" onClick={() => onOpenVM({ namespace, vmName })} className="text-xs font-medium text-indigo-700 hover:underline">Inspect VM</button>
      <button type="button" onClick={() => onOpenMigration({ namespace, vmName })} className="text-xs font-medium text-indigo-700 hover:underline">Check Live Migration</button>
    </span>
  ) : null;

  return (
    <div className="space-y-6">
      <DiagnosticToolbar
        versions={versions}
        selectedVersion={selectedVersion}
        onVersionChange={onVersionChange}
        onRun={reload}
        runLabel="Check Drain Blockers"
        loading={loading}
        fetchMarkdown={() => getDiagnosticsDrainMarkdown(workspaceName, selectedVersion, targetNode || undefined)}
        apiUrl={getDiagnosticsDrainApiUrl(workspaceName, selectedVersion, targetNode || undefined, 'markdown')}
        markdownSuccessMessage="Copied Drain Blocker Markdown to clipboard!"
        curlSuccessMessage="Copied Drain Blocker API cURL to clipboard!"
        extraActions={
          targetNode ? (
            <span className="inline-flex items-center gap-1.5 rounded-md border border-indigo-200 bg-indigo-50 px-2.5 py-1 text-xs font-medium text-indigo-800">
              Node: <span className="font-mono">{targetNode}</span>
              <button
                type="button"
                onClick={() => onNodeChange?.(undefined)}
                className="text-indigo-500 hover:text-indigo-800"
                title="Show all nodes"
              >
                <X className="h-3.5 w-3.5" />
              </button>
            </span>
          ) : undefined
        }
      />

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to run drain blocker check</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Analyzing cordoned nodes, Last Healthy Replicas, PDBs, and stuck VMIMs...</p>
        </div>
      )}

      {report && data && (
        <>
          <DiagnosticStatusBanner
            status={report.status}
            title={`DRAIN / MAINTENANCE STATUS: ${report.status.toUpperCase()}`}
            summary={report.summary}
            badges={
              <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                KubeVirt CPU Model: {data.kubeVirtCPUModel || 'not set'}
              </span>
            }
          />

          <DiagnosticFindingsPanel
            findings={report.findings}
            counts={report.counts}
            emptyMessage="No findings in the available data."
            renderActions={(finding) => {
              if (finding.resource?.startsWith('vmim/') && data.stuckMigrations.length > 0) {
                if (data.stuckMigrations.length === 1) {
                  const migration = data.stuckMigrations[0];
                  return vmActions(migration.namespace, migration.vmiName);
                }
                return (
                  <button
                    type="button"
                    onClick={() => {
                      setDetailTab('migrations');
                      detailRef.current?.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
                    }}
                    className="mt-2 text-xs font-medium text-indigo-700 hover:underline"
                  >
                    View Active Migrations ({data.stuckMigrations.length})
                  </button>
                );
              }
              if (finding.resource?.startsWith('vm/')) {
                const parts = finding.resource.split('/');
                if (parts.length === 3 && parts[1] && parts[2]) {
                  return (
                    <span className="inline-flex flex-wrap gap-3 mt-2">
                      <button type="button" onClick={() => onOpenVM({ namespace: parts[1], vmName: parts[2] })} className="text-xs font-medium text-indigo-700 hover:underline">Inspect VM</button>
                      <button type="button" onClick={() => onOpenStorage()} className="text-xs font-medium text-indigo-700 hover:underline">Storage / Longhorn</button>
                    </span>
                  );
                }
              }
              return null;
            }}
          />

          {(!data.lastReplicaCheck.complete || !data.pdbCheck.complete || (report.warnings?.length ?? 0) > 0) && (
            <div className="rounded-lg border border-amber-200 bg-amber-50 p-4 text-sm text-amber-900">
              <p className="font-medium">Some diagnostic data is incomplete</p>
              <ul className="mt-1 list-disc pl-5">
                {data.lastReplicaCheck.reasons.map((reason) => <li key={`replica-${reason}`}>Last-replica check: {reason}</li>)}
                {data.pdbCheck.reasons.map((reason) => <li key={`pdb-${reason}`}>PDB check: {reason}</li>)}
                {report.warnings?.map((warning) => <li key={warning}>{warning}</li>)}
              </ul>
            </div>
          )}

          {/* Detail Tabs */}
          <div ref={detailRef} className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'blockers', label: `Last-Replica Risks (${data.lastReplicaBlockers.length})` },
                  { id: 'pdbs', label: `Zero-Disruption PDBs (${data.blockingPDBs.length})` },
                  { id: 'migrations', label: `Active Migrations (${data.stuckMigrations.length})` },
                  { id: 'pods', label: `Un-evicted Pods (${data.unevictedPods.length})` },
                  { id: 'nodes', label: `Nodes (${data.nodes.length})` },
                ] as { id: DrainDetailTab; label: string }[]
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

            <div className="overflow-x-auto">
              {detailTab === 'blockers' && (
                data.lastReplicaBlockers.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">{data.lastReplicaCheck.complete ? 'No potential last-replica risks found in the available data.' : 'Last-replica check incomplete; absence of risks cannot be confirmed.'}</div>
                ) : (
                  <>
                  <p className="px-4 py-3 text-xs text-gray-600">Potential risks only: the available data has one running, non-failed replica on the VM node. Verify Longhorn health; this does not confirm a blocked drain.</p>
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                        <th className="px-4 py-2.5 text-left">Longhorn Volume</th>
                        <th className="px-4 py-2.5 text-left">Node context</th>
                        <th className="px-4 py-2.5 text-left">Actions</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.lastReplicaBlockers.map((b, i) => (
                        <tr key={i}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-red-700">{b.nodeName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-900">{b.vmNamespace}/{b.vmName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{b.pvcName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{b.longhornVolume}</td>
                          <td className="px-4 py-2.5 text-xs">{b.onTargetNode ? 'Selected / cordoned / draining' : 'Not selected or draining'}</td>
                          <td className="px-4 py-2.5">
                            <span className="inline-flex flex-wrap gap-2">
                              <button type="button" onClick={() => onOpenVM({ namespace: b.vmNamespace, vmName: b.vmName })} className="text-xs font-medium text-indigo-700 hover:underline">Inspect VM</button>
                              <button type="button" onClick={() => onOpenStorage(b.longhornVolume)} className="text-xs font-medium text-indigo-700 hover:underline">Storage / Longhorn</button>
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  </>
                )
              )}

              {detailTab === 'pdbs' && (
                data.blockingPDBs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">{data.pdbCheck.complete ? 'No zero-disruption PodDisruptionBudgets found in the available data.' : 'PDB check incomplete; absence of risks cannot be confirmed.'}</div>
                ) : (
                  <>
                  <p className="px-4 py-3 text-xs text-gray-600">Healthy / Desired shows healthy pods versus the required number. Zero allowed disruptions may affect eviction of matching pods; it does not confirm a blocked drain.</p>
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace / PDB</th>
                        <th className="px-4 py-2.5 text-left">Healthy / Desired</th>
                        <th className="px-4 py-2.5 text-right">Expected Pods</th>
                        <th className="px-4 py-2.5 text-right">Disruptions Allowed</th>
                        <th className="px-4 py-2.5 text-left">Matching nodes</th>
                        <th className="px-4 py-2.5 text-left">Selected / draining nodes</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.blockingPDBs.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.namespace}/{p.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{p.currentHealthy} / {p.desiredHealthy}</td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs">{p.expectedPods}</td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs text-red-600 font-semibold">{p.disruptionsAllowed}</td>
                          <td className="px-4 py-2.5 text-xs">{p.matchingNodes.join(', ') || '—'}</td>
                          <td className="px-4 py-2.5 text-xs">{p.targetNodes.join(', ') || '—'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  </>
                )
              )}

              {detailTab === 'migrations' && (
                data.stuckMigrations.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No active/in-progress VM migrations.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Migration</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                        <th className="px-4 py-2.5 text-left">Phase</th>
                        <th className="px-4 py-2.5 text-left">Source → Target</th>
                        <th className="px-4 py-2.5 text-left">Actions</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.stuckMigrations.map((m) => (
                        <tr key={`${m.namespace}/${m.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{
                                resourceType: 'virtualmachineinstancemigration.kubevirt.io',
                                namespace: m.namespace,
                                name: m.name,
                                label: `VMIM ${m.namespace}/${m.name}`,
                              }}
                              onOpen={onViewResourceYaml}
                            >
                              {m.namespace}/{m.name}
                            </ResourceYamlLink>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{m.vmiName}</td>
                          <td className="px-4 py-2.5 text-xs"><span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">{m.phase}</span></td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{m.sourceNode || '-'} → {m.targetNode || '-'}</td>
                          <td className="px-4 py-2.5">{vmActions(m.namespace, m.vmiName)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'pods' && (
                data.unevictedPods.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No un-evicted non-DaemonSet pods on draining/cordoned nodes.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">Namespace / Pod</th>
                        <th className="px-4 py-2.5 text-left">Owner</th>
                        <th className="px-4 py-2.5 text-left">Phase</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unevictedPods.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{p.nodeName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{ resourceType: 'pod', namespace: p.namespace, name: p.name }}
                              onOpen={onViewResourceYaml}
                            >
                              {p.namespace}/{p.name}
                            </ResourceYamlLink>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{p.ownerKind || '-'}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{p.phase}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'nodes' && (
                <table className="min-w-full divide-y divide-gray-200 text-sm">
                  <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                    <tr>
                      <th className="px-4 py-2.5 text-left">Node</th>
                      <th className="px-4 py-2.5 text-left">Status</th>
                      <th className="px-4 py-2.5 text-left">Drain Annotations</th>
                      <th className="px-4 py-2.5 text-right">Non-DS Pods</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-gray-100">
                    {data.nodes.map((n) => (
                      <tr key={n.name}>
                        <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                          <ResourceYamlLink
                            target={{ resourceType: 'node', name: n.name }}
                            onOpen={onViewResourceYaml}
                          />
                        </td>
                        <td className="px-4 py-2.5 text-xs space-x-1">
                          <span className={`px-2 py-0.5 rounded font-medium ${n.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                            {n.ready ? 'Ready' : 'NotReady'}
                          </span>
                          {n.unschedulable && <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800">Cordoned</span>}
                        </td>
                        <td className="px-4 py-2.5 text-xs text-gray-600">
                          {n.maintainStatus ? `maintain=${n.maintainStatus}` : ''}
                          {n.drainRequested ? ' drain-requested' : ''}
                          {n.drainForced ? ' (forced)' : ''}
                          {!n.maintainStatus && !n.drainRequested ? '-' : ''}
                        </td>
                        <td className="px-4 py-2.5 text-right font-mono text-xs">{n.activePods}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

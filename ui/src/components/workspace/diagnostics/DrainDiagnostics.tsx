import React, { useState } from 'react';
import { Loader2, XCircle } from 'lucide-react';
import {
  getDiagnosticsDrain,
  getDiagnosticsDrainMarkdown,
  getDiagnosticsDrainApiUrl,
} from '../../../api/client';
import type { Version } from '../../../types';
import { DiagnosticToolbar } from './DiagnosticToolbar';
import { DiagnosticStatusBanner } from './DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from './DiagnosticFindingsPanel';
import { useAutoDiagnostic } from './utils';

interface DrainDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type DrainDetailTab = 'blockers' | 'pdbs' | 'migrations' | 'pods' | 'nodes';

export const DrainDiagnostics: React.FC<DrainDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
}) => {
  const { report, loading, error, reload } = useAutoDiagnostic(
    workspaceName,
    selectedVersion,
    getDiagnosticsDrain,
    'Failed to run drain diagnostics'
  );
  const [detailTab, setDetailTab] = useState<DrainDetailTab>('blockers');

  const data = report?.data;

  return (
    <div className="space-y-6">
      <DiagnosticToolbar
        versions={versions}
        selectedVersion={selectedVersion}
        onVersionChange={onVersionChange}
        onRun={reload}
        runLabel="Check Drain Blockers"
        loading={loading}
        fetchMarkdown={() => getDiagnosticsDrainMarkdown(workspaceName, selectedVersion)}
        apiUrl={getDiagnosticsDrainApiUrl(workspaceName, selectedVersion, undefined, 'markdown')}
        markdownSuccessMessage="Copied Drain Blocker Markdown to clipboard!"
        curlSuccessMessage="Copied Drain Blocker API cURL to clipboard!"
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
            emptyMessage="No drain blockers detected."
          />

          {/* Detail Tabs */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'blockers', label: `Last-Replica VMs (${data.lastReplicaBlockers.length})` },
                  { id: 'pdbs', label: `Blocking PDBs (${data.blockingPDBs.length})` },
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
                  <div className="p-6 text-center text-sm text-gray-500">No VMs blocked by a last healthy Longhorn replica.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                        <th className="px-4 py-2.5 text-left">Longhorn Volume</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.lastReplicaBlockers.map((b, i) => (
                        <tr key={i}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-red-700">{b.nodeName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-900">{b.vmNamespace}/{b.vmName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{b.pvcName}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{b.longhornVolume}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'pdbs' && (
                data.blockingPDBs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No zero-disruption PodDisruptionBudgets found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace / PDB</th>
                        <th className="px-4 py-2.5 text-left">Healthy / Desired</th>
                        <th className="px-4 py-2.5 text-right">Expected Pods</th>
                        <th className="px-4 py-2.5 text-right">Disruptions Allowed</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.blockingPDBs.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.namespace}/{p.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{p.currentHealthy} / {p.desiredHealthy}</td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs">{p.expectedPods}</td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs text-red-600 font-semibold">{p.disruptionsAllowed}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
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
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.stuckMigrations.map((m) => (
                        <tr key={`${m.namespace}/${m.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{m.namespace}/{m.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{m.vmiName}</td>
                          <td className="px-4 py-2.5 text-xs"><span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">{m.phase}</span></td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{m.sourceNode || '-'} → {m.targetNode || '-'}</td>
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
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.namespace}/{p.name}</td>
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
                        <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{n.name}</td>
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

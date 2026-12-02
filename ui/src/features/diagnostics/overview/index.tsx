import React, { useState } from 'react';
import {
  XCircle,
  Server,
  Box,
  HardDrive,
  Monitor,
  Bell,
  ArrowUpCircle,
  FolderOpen,
  Loader2,
} from 'lucide-react';
import {
  getDiagnosticsOverview,
  getDiagnosticsOverviewMarkdown,
  getDiagnosticsOverviewApiUrl,
} from '../../../api';
import type { Version, VMSelection } from '../../../types';
import { BundleNamespaceCoverage } from '../shared/BundleNamespaceCoverage';
import { DiagnosticToolbar } from '../shared/DiagnosticToolbar';
import { DiagnosticStatusBanner } from '../shared/DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from '../shared/DiagnosticFindingsPanel';
import { useAutoDiagnostic } from '../shared/utils';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface ClusterOverviewProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  onOpenVM?: (selection: VMSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

type DetailTab = 'nodes' | 'pods' | 'volumes' | 'vms' | 'upgrades' | 'events';

export const ClusterOverview: React.FC<ClusterOverviewProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
  onOpenVM,
  onViewResourceYaml,
}) => {
  const { report, loading, error, reload } = useAutoDiagnostic(
    workspaceName,
    selectedVersion,
    getDiagnosticsOverview,
    'Failed to run cluster overview diagnostic'
  );
  const [detailTab, setDetailTab] = useState<DetailTab>('nodes');

  const data = report?.data;

  return (
    <div className="space-y-6">
      <DiagnosticToolbar
        versions={versions}
        selectedVersion={selectedVersion}
        onVersionChange={onVersionChange}
        onRun={reload}
        runLabel="Run Overview"
        loading={loading}
        fetchMarkdown={() => getDiagnosticsOverviewMarkdown(workspaceName, selectedVersion)}
        apiUrl={getDiagnosticsOverviewApiUrl(workspaceName, selectedVersion, 'markdown')}
        markdownSuccessMessage="Copied Markdown diagnostic report to clipboard!"
        curlSuccessMessage="Copied Diagnostics API cURL command to clipboard!"
      />

      {versions.length === 0 && (
        <div className="bg-yellow-50 border border-yellow-200 rounded-lg p-4 text-sm text-yellow-800">
          No versions available in this workspace yet. Upload a support bundle or kubeconfig first.
        </div>
      )}

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to run overview diagnostic</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
            <p className="mt-2 text-xs text-red-700">
              Tip: For support bundle versions, make sure the simulator container is started in the Versions tab.
            </p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Collecting cluster health data in parallel...</p>
          <p className="text-xs text-gray-400 mt-1">Querying nodes, pods, Longhorn volumes, VMs, upgrades, and warning events</p>
        </div>
      )}

      {report && data && (
        <>
          <DiagnosticStatusBanner
            status={report.status}
            title={`CLUSTER STATUS: ${report.status.toUpperCase()}`}
            summary={report.summary}
            badges={
              <>
                {data.harvesterVersion && (
                  <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                    Harvester {data.harvesterVersion}
                  </span>
                )}
                {data.kubernetesVersion && (
                  <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                    K8s {data.kubernetesVersion}
                  </span>
                )}
                {report.bundleContext?.versionType && (
                  <span className="text-xs font-mono px-2 py-0.5 rounded bg-white/80 border border-current/20">
                    {report.bundleContext.versionType}
                  </span>
                )}
              </>
            }
            subtitle={
              report.bundleContext?.metadata?.issueDescription ? (
                <>
                  Bundle Description: {report.bundleContext.metadata.issueDescription}
                  {report.bundleContext.metadata.bundleCreatedAt
                    ? ` (${report.bundleContext.metadata.bundleCreatedAt})`
                    : ''}
                </>
              ) : undefined
            }
            rightContent={
              report.bundleContext?.hasExtractedFiles ? (
                <div className="text-xs bg-white/70 rounded px-2.5 py-1.5 border border-black/10 flex items-center gap-1.5">
                  <FolderOpen className="h-3.5 w-3.5 shrink-0" />
                  <span>
                    Extracted files ready ({report.bundleContext.hasPodLogs ? 'pod logs' : ''}
                    {report.bundleContext.hasPodLogs && report.bundleContext.hasNodeLogs ? ' + ' : ''}
                    {report.bundleContext.hasNodeLogs ? 'node logs' : ''})
                  </span>
                </div>
              ) : undefined
            }
          />

          <BundleNamespaceCoverage bundleContext={report.bundleContext} />

          {/* KPI Summary Cards */}
          <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
            <button
              onClick={() => setDetailTab('nodes')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'nodes' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Nodes</span>
                <Server className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">
                  {data.summary.nodesReady}/{data.summary.nodesTotal}
                </span>
                <span className="text-xs text-gray-500">Ready</span>
              </div>
              {data.summary.nodesNotReady > 0 && (
                <p className="text-xs text-red-600 mt-1">{data.summary.nodesNotReady} NotReady</p>
              )}
              {data.summary.nodesUnschedulable > 0 && (
                <p className="text-xs text-yellow-700 mt-0.5">{data.summary.nodesUnschedulable} Cordoned</p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('pods')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'pods' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Unhealthy Pods</span>
                <Box className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.podsUnhealthy > 0 ? 'text-red-600' : 'text-gray-900'}`}>
                  {data.summary.podsUnhealthy}
                </span>
                <span className="text-xs text-gray-500">/ {data.summary.podsTotal} total</span>
              </div>
            </button>

            <button
              onClick={() => setDetailTab('volumes')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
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
                  {data.summary.volumesFaulted > 0 ? `${data.summary.volumesFaulted} faulted ` : ''}
                  {data.summary.volumesDegraded > 0 ? `${data.summary.volumesDegraded} degraded` : ''}
                </p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('vms')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'vms' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>VirtualMachines</span>
                <Monitor className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className="text-2xl font-bold text-gray-900">{data.summary.vmsTotal}</span>
                <span className="text-xs text-gray-500">{data.summary.vmsRunning} running</span>
              </div>
              {data.summary.vmsAbnormal > 0 && (
                <p className="text-xs text-yellow-700 mt-1">{data.summary.vmsAbnormal} abnormal</p>
              )}
            </button>

            <button
              onClick={() => setDetailTab('events')}
              className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
                detailTab === 'events' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
              }`}
            >
              <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
                <span>Warning Events</span>
                <Bell className="h-4 w-4" />
              </div>
              <div className="mt-2 flex items-baseline gap-2">
                <span className={`text-2xl font-bold ${data.summary.warningEventsTotal > 0 ? 'text-yellow-700' : 'text-gray-900'}`}>
                  {data.summary.warningEventsTotal}
                </span>
                <span className="text-xs text-gray-500">warnings</span>
              </div>
            </button>
          </div>

          <DiagnosticFindingsPanel
            findings={report.findings}
            counts={report.counts}
            showCategory
            renderActions={(finding) => {
              if (!onOpenVM || !finding.resource?.startsWith('vm/')) return null;
              const parts = finding.resource.split('/');
              if (parts.length !== 3 || !parts[1] || !parts[2]) return null;
              return (
                <div className="mt-2">
                  <button
                    type="button"
                    onClick={() => onOpenVM({ namespace: parts[1], vmName: parts[2] })}
                    className="text-xs font-medium text-indigo-700 hover:underline"
                  >
                    Inspect VM →
                  </button>
                </div>
              );
            }}
          />

          {/* Detail Tables */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'nodes', label: `Nodes (${data.nodes.length})` },
                  { id: 'pods', label: `Unhealthy Pods (${data.unhealthyPods.length})` },
                  { id: 'volumes', label: `Unhealthy Volumes (${data.unhealthyVolumes.length})` },
                  { id: 'vms', label: `Abnormal VMs (${data.abnormalVMs.length})` },
                  { id: 'upgrades', label: `Upgrades (${data.upgrades.length})` },
                  { id: 'events', label: `Warning Events (${data.recentWarningEvents.length})` },
                ] as { id: DetailTab; label: string }[]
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
              {detailTab === 'nodes' && (
                <table className="min-w-full divide-y divide-gray-200 text-sm">
                  <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                    <tr>
                      <th className="px-4 py-2.5 text-left">Node</th>
                      <th className="px-4 py-2.5 text-left">Status</th>
                      <th className="px-4 py-2.5 text-left">Roles</th>
                      <th className="px-4 py-2.5 text-left">Kubelet</th>
                      <th className="px-4 py-2.5 text-left">Pressures / Taints</th>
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
                        <td className="px-4 py-2.5">
                          <span
                            className={`text-xs px-2 py-0.5 rounded-full font-medium ${
                              n.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                            }`}
                          >
                            {n.ready ? 'Ready' : 'NotReady'}
                          </span>
                          {n.unschedulable && (
                            <span className="ml-1.5 text-xs px-2 py-0.5 rounded-full bg-yellow-100 text-yellow-800">
                              Cordoned
                            </span>
                          )}
                        </td>
                        <td className="px-4 py-2.5 text-xs text-gray-600">{n.roles.join(', ') || '-'}</td>
                        <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{n.kubeletVersion}</td>
                        <td className="px-4 py-2.5 text-xs text-gray-600">
                          {n.pressures.length > 0 && (
                            <span className="text-red-700 font-medium mr-2">{n.pressures.join(', ')}</span>
                          )}
                          {n.taints.length > 0 ? n.taints.join(', ') : n.pressures.length === 0 ? 'None' : ''}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}

              {detailTab === 'pods' && (
                data.unhealthyPods.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">All pods are healthy.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace</th>
                        <th className="px-4 py-2.5 text-left">Pod</th>
                        <th className="px-4 py-2.5 text-left">Ready</th>
                        <th className="px-4 py-2.5 text-left">Reason / Phase</th>
                        <th className="px-4 py-2.5 text-right">Restarts</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unhealthyPods.map((p) => (
                        <tr key={`${p.namespace}/${p.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.namespace}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{ resourceType: 'pod', namespace: p.namespace, name: p.name }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.readyCount}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className="px-2 py-0.5 rounded bg-red-100 text-red-800 font-medium">{p.reason}</span>
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs text-gray-900">{p.restarts}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.nodeName || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'volumes' && (
                data.unhealthyVolumes.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No degraded or faulted Longhorn volumes.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Volume</th>
                        <th className="px-4 py-2.5 text-left">State</th>
                        <th className="px-4 py-2.5 text-left">Robustness</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">PVC</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.unhealthyVolumes.map((v) => (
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
                                v.robustness.toLowerCase() === 'faulted'
                                  ? 'bg-red-100 text-red-800'
                                  : 'bg-yellow-100 text-yellow-800'
                              }`}
                            >
                              {v.robustness}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{v.nodeID || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
                            {v.pvcName ? `${v.pvcNamespace}/${v.pvcName}` : '-'}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'vms' && (
                data.abnormalVMs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">All VirtualMachines are Running or Stopped normally.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace</th>
                        <th className="px-4 py-2.5 text-left">VM</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Reason</th>
                        {onOpenVM && <th className="px-4 py-2.5 text-left">Actions</th>}
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.abnormalVMs.map((vm) => (
                        <tr key={`${vm.namespace}/${vm.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{vm.namespace}</td>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{
                                resourceType: 'virtualmachine.kubevirt.io',
                                namespace: vm.namespace,
                                name: vm.name,
                                label: `VM ${vm.namespace}/${vm.name}`,
                              }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">
                              {vm.printableStatus}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{vm.reason || '-'}</td>
                          {onOpenVM && (
                            <td className="px-4 py-2.5">
                              <button
                                type="button"
                                onClick={() => onOpenVM({ namespace: vm.namespace, vmName: vm.name })}
                                className="text-xs font-medium text-indigo-700 hover:underline"
                              >
                                Inspect VM →
                              </button>
                            </td>
                          )}
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'upgrades' && (
                data.upgrades.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Harvester Upgrade resources found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Upgrade</th>
                        <th className="px-4 py-2.5 text-left">Target Version</th>
                        <th className="px-4 py-2.5 text-left">State</th>
                        <th className="px-4 py-2.5 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.upgrades.map((u) => (
                        <tr key={`${u.namespace}/${u.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900 flex items-center gap-1.5">
                            <ArrowUpCircle className="h-4 w-4 text-indigo-500" />
                            {u.name}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{u.version}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span
                              className={`px-2 py-0.5 rounded font-medium ${
                                u.failed
                                  ? 'bg-red-100 text-red-800'
                                  : u.completed
                                  ? 'bg-green-100 text-green-800'
                                  : 'bg-blue-100 text-blue-800'
                              }`}
                            >
                              {u.state}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{u.message || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'events' && (
                data.recentWarningEvents.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No Warning events found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Last Seen</th>
                        <th className="px-4 py-2.5 text-left">Reason</th>
                        <th className="px-4 py-2.5 text-left">Object</th>
                        <th className="px-4 py-2.5 text-right">Count</th>
                        <th className="px-4 py-2.5 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.recentWarningEvents.map((e, idx) => (
                        <tr key={idx}>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-500 whitespace-nowrap">{e.lastTimestamp}</td>
                          <td className="px-4 py-2.5 text-xs font-medium text-yellow-800 whitespace-nowrap">{e.reason}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700 whitespace-nowrap">
                            {e.involvedKind}/{e.involvedName}
                          </td>
                          <td className="px-4 py-2.5 text-right font-mono text-xs text-gray-700">{e.count}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-700 break-words max-w-xl">{e.message}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}
            </div>
          </div>

          {report.warnings && report.warnings.length > 0 && (
            <div className="bg-gray-50 border border-gray-200 rounded-lg p-3 text-xs text-gray-600">
              <span className="font-medium">Collection warnings:</span> {report.warnings.join(' | ')}
            </div>
          )}
        </>
      )}
    </div>
  );
};

import React, { useState } from 'react';
import { Loader2, XCircle, ArrowUpCircle, FileText } from 'lucide-react';
import {
  getDiagnosticsUpgrade,
  getDiagnosticsUpgradeMarkdown,
  getDiagnosticsUpgradeApiUrl,
} from '../../../api';
import type { Version } from '../../../types';
import { DiagnosticToolbar } from '../shared/DiagnosticToolbar';
import { DiagnosticStatusBanner } from '../shared/DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from '../shared/DiagnosticFindingsPanel';
import { useAutoDiagnostic } from '../shared/utils';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface UpgradeDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  onOpenDrain: () => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

type UpgradeDetailTab = 'upgrades' | 'charts' | 'plans' | 'jobs' | 'logs';

export const UpgradeDiagnostics: React.FC<UpgradeDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
  onOpenDrain,
  onViewResourceYaml,
}) => {
  const { report, loading, error, reload } = useAutoDiagnostic(
    workspaceName,
    selectedVersion,
    getDiagnosticsUpgrade,
    'Failed to run upgrade diagnostics'
  );
  const [detailTab, setDetailTab] = useState<UpgradeDetailTab>('upgrades');

  const data = report?.data;

  return (
    <div className="space-y-6">
      <DiagnosticToolbar
        versions={versions}
        selectedVersion={selectedVersion}
        onVersionChange={onVersionChange}
        onRun={reload}
        runLabel="Run Upgrade Check"
        loading={loading}
        fetchMarkdown={() => getDiagnosticsUpgradeMarkdown(workspaceName, selectedVersion)}
        apiUrl={getDiagnosticsUpgradeApiUrl(workspaceName, selectedVersion, 'markdown')}
        markdownSuccessMessage="Copied Upgrade Diagnostics Markdown to clipboard!"
        curlSuccessMessage="Copied Upgrade Diagnostics API cURL to clipboard!"
        extraActions={
          <button
            type="button"
            onClick={onOpenDrain}
            className="inline-flex items-center rounded-md border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-sm font-medium text-indigo-700 hover:bg-indigo-100"
          >
            Check Drain Blockers →
          </button>
        }
      />

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to run upgrade diagnostics</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Inspecting Harvester Upgrades, SUC Plans, and Upgrade Jobs...</p>
        </div>
      )}

      {report && data && (
        <>
          <DiagnosticStatusBanner
            status={report.status}
            title={`UPGRADE STATUS: ${report.status.toUpperCase()}`}
            summary={report.summary}
          />

          <DiagnosticFindingsPanel
            findings={report.findings}
            counts={report.counts}
            renderActions={(finding) => {
              const text = `${finding.title} ${finding.message} ${finding.suggestion || ''}`.toLowerCase();
              if (!text.includes('pre-draining') && !text.includes('drain')) return null;
              return (
                <div className="mt-2">
                  <button
                    type="button"
                    onClick={onOpenDrain}
                    className="text-xs font-medium text-indigo-700 hover:underline"
                  >
                    Check Drain Blockers →
                  </button>
                </div>
              );
            }}
          />

          {/* Detail Tabs */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'upgrades', label: `Upgrades (${data.upgrades.length + (data.upgradeV2Plans?.length || 0)})` },
                  { id: 'charts', label: `ManagedCharts (${data.managedCharts?.length || 0})` },
                  { id: 'plans', label: `SUC Plans (${data.plans.length})` },
                  { id: 'jobs', label: `Upgrade Jobs (${data.jobs.length})` },
                  { id: 'logs', label: `Bundle Logs (${data.upgradeLogFiles?.length || 0})` },
                ] as { id: UpgradeDetailTab; label: string }[]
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

            <div className="p-4">
              {detailTab === 'upgrades' && (
                data.upgrades.length === 0 && (data.upgradeV2Plans?.length || 0) === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No Harvester Upgrade or UpgradePlan (V2) resources found.</div>
                ) : (
                  <div className="space-y-4">
                    {(data.upgradeV2Plans || []).map((p) => (
                      <div key={`${p.namespace}/${p.name}`} className="border border-indigo-200 rounded-lg overflow-hidden">
                        <div className="px-4 py-3 bg-indigo-50 border-b flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <ArrowUpCircle className="h-4 w-4 text-indigo-600" />
                            <span className="text-xs px-1.5 py-0.5 rounded bg-indigo-600 text-white font-semibold">V2</span>
                            <span className="font-mono text-sm font-semibold text-gray-900">{p.namespace}/{p.name}</span>
                            {p.version && <span className="text-xs font-mono text-gray-600">→ {p.version}</span>}
                          </div>
                          <span className="text-xs px-2.5 py-0.5 rounded-full bg-indigo-100 text-indigo-800 font-medium">
                            {p.currentPhase || 'Unknown'}
                          </span>
                        </div>
                        {p.conditions.length > 0 && (
                          <div className="p-3 flex flex-wrap gap-2">
                            {p.conditions.map((c) => (
                              <span
                                key={c.type}
                                title={c.message || c.reason || ''}
                                className={`text-xs px-2 py-1 rounded border ${
                                  c.status === 'True'
                                    ? 'bg-green-50 border-green-200 text-green-800'
                                    : c.status === 'False'
                                    ? 'bg-red-50 border-red-200 text-red-800'
                                    : 'bg-gray-50 border-gray-200 text-gray-700'
                                }`}
                              >
                                {c.type}: {c.status}
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    ))}
                    {data.upgrades.map((u) => (
                      <div key={`${u.namespace}/${u.name}`} className="border border-gray-200 rounded-lg overflow-hidden">
                        <div className="px-4 py-3 bg-gray-50 border-b flex flex-wrap items-center justify-between gap-2">
                          <div className="flex items-center gap-2">
                            <ArrowUpCircle className="h-4 w-4 text-indigo-600" />
                            <ResourceYamlLink
                              target={{
                                resourceType: 'upgrades.harvesterhci.io',
                                namespace: u.namespace,
                                name: u.name,
                                label: `Upgrade ${u.namespace}/${u.name}`,
                              }}
                              onOpen={onViewResourceYaml}
                              className="text-sm font-semibold text-gray-900"
                            />
                            <span className="text-xs font-mono text-gray-600">
                              {u.previousVersion || '?'} → {u.targetVersion}
                            </span>
                          </div>
                          <span
                            className={`text-xs px-2.5 py-0.5 rounded-full font-medium ${
                              u.failed
                                ? 'bg-red-100 text-red-800'
                                : u.completed
                                ? 'bg-green-100 text-green-800'
                                : 'bg-blue-100 text-blue-800'
                            }`}
                          >
                            {u.state}
                          </span>
                        </div>

                        {u.nodeStatuses.length > 0 && (
                          <div className="p-3 border-b">
                            <div className="text-xs font-semibold text-gray-600 uppercase mb-2">Node Stages</div>
                            <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                              {u.nodeStatuses.map((ns) => (
                                <div key={ns.nodeName} className="p-2.5 rounded border border-gray-100 bg-gray-50/50 text-xs">
                                  <div className="flex items-center justify-between">
                                    <span className="font-mono font-medium text-gray-900">{ns.nodeName}</span>
                                    <span className="px-2 py-0.5 rounded bg-indigo-50 text-indigo-800 font-medium">{ns.state || '-'}</span>
                                  </div>
                                  {(ns.message || ns.reason) && (
                                    <p className="text-gray-600 mt-1 break-words">{ns.message || ns.reason}</p>
                                  )}
                                </div>
                              ))}
                            </div>
                          </div>
                        )}

                        {u.conditions.length > 0 && (
                          <div className="p-3">
                            <div className="text-xs font-semibold text-gray-600 uppercase mb-2">Conditions</div>
                            <div className="flex flex-wrap gap-2">
                              {u.conditions.map((c) => (
                                <span
                                  key={c.type}
                                  title={c.message || c.reason || ''}
                                  className={`text-xs px-2 py-1 rounded border ${
                                    c.status === 'True'
                                      ? 'bg-green-50 border-green-200 text-green-800'
                                      : c.status === 'False'
                                      ? 'bg-red-50 border-red-200 text-red-800'
                                      : 'bg-gray-50 border-gray-200 text-gray-700'
                                  }`}
                                >
                                  {c.type}: {c.status}
                                </span>
                              ))}
                            </div>
                          </div>
                        )}
                      </div>
                    ))}
                  </div>
                )
              )}

              {detailTab === 'charts' && (
                (data.managedCharts?.length || 0) === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No ManagedCharts found in fleet-local.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2 text-left">ManagedChart</th>
                        <th className="px-4 py-2 text-left">Status</th>
                        <th className="px-4 py-2 text-left">Ready</th>
                        <th className="px-4 py-2 text-left">Non-Ready Resources / Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {(data.managedCharts || []).map((mc) => (
                        <tr key={mc.name}>
                          <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{
                                resourceType: 'managedcharts.management.cattle.io',
                                namespace: 'fleet-local',
                                name: mc.name,
                              }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-4 py-2 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${mc.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {mc.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-4 py-2 font-mono text-xs text-gray-600">{mc.readyCount}/{mc.desiredReady}</td>
                          <td className="px-4 py-2 text-xs text-gray-700">
                            {(mc.nonReadyResources || []).length > 0 ? (
                              <ul className="space-y-0.5">
                                {mc.nonReadyResources.map((nr, i) => (
                                  <li key={i} className="font-mono">
                                    {nr.kind}/{nr.namespace ? `${nr.namespace}/` : ''}{nr.name}
                                    {nr.message ? `: ${nr.message}` : ''}
                                  </li>
                                ))}
                              </ul>
                            ) : (
                              mc.message || '-'
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'plans' && (
                data.plans.length === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No System Upgrade Controller plans found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2 text-left">Plan</th>
                        <th className="px-4 py-2 text-left">Version</th>
                        <th className="px-4 py-2 text-left">Applying Nodes</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.plans.map((p) => (
                        <tr key={p.name}>
                          <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{p.name}</td>
                          <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.version || '-'}</td>
                          <td className="px-4 py-2 font-mono text-xs text-gray-700">{p.applying?.join(', ') || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'jobs' && (
                data.jobs.length === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">No upgrade jobs found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2 text-left">Namespace</th>
                        <th className="px-4 py-2 text-left">Job</th>
                        <th className="px-4 py-2 text-left">Status</th>
                        <th className="px-4 py-2 text-right">Succeeded / Failed / Active</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.jobs.map((j) => (
                        <tr key={`${j.namespace}/${j.name}`}>
                          <td className="px-4 py-2 font-mono text-xs text-gray-600">{j.namespace}</td>
                          <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{j.name}</td>
                          <td className="px-4 py-2 text-xs">
                            <span
                              className={`px-2 py-0.5 rounded font-medium ${
                                j.status === 'Failed'
                                  ? 'bg-red-100 text-red-800'
                                  : j.status === 'Succeeded'
                                  ? 'bg-green-100 text-green-800'
                                  : 'bg-blue-100 text-blue-800'
                              }`}
                            >
                              {j.status}
                            </span>
                          </td>
                          <td className="px-4 py-2 text-right font-mono text-xs">
                            {j.succeeded} / <span className={j.failed > 0 ? 'text-red-600 font-semibold' : ''}>{j.failed}</span> / {j.active}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'logs' && (
                !data.upgradeLogFiles || data.upgradeLogFiles.length === 0 ? (
                  <div className="p-4 text-center text-sm text-gray-500">
                    No upgrade log files found in extracted bundle (open Node Explorer first to extract bundle files if needed).
                  </div>
                ) : (
                  <ul className="divide-y divide-gray-100 text-xs font-mono">
                    {data.upgradeLogFiles.map((file) => (
                      <li key={file} className="py-2 px-2 flex items-center gap-2 text-gray-800">
                        <FileText className="h-3.5 w-3.5 text-gray-400 shrink-0" />
                        <span>{file}</span>
                      </li>
                    ))}
                  </ul>
                )
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

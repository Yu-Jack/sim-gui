import React, { useState } from 'react';
import { XCircle, FolderOpen, Loader2 } from 'lucide-react';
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
import type { ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { OverviewCPUModelsTab } from './OverviewCPUModelsTab';
import { OverviewSummaryCards, type OverviewDetailTab } from './OverviewSummaryCards';
import { OverviewNodesTab } from './OverviewNodesTab';
import { OverviewPodsTab } from './OverviewPodsTab';
import { OverviewVolumesTab } from './OverviewVolumesTab';
import { OverviewVMsTab } from './OverviewVMsTab';
import { OverviewUpgradesTab } from './OverviewUpgradesTab';
import { OverviewEventsTab } from './OverviewEventsTab';
import { OverviewComparison } from './OverviewComparison';

interface ClusterOverviewProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  onOpenVM?: (selection: VMSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const ClusterOverview: React.FC<ClusterOverviewProps> = (props) => {
  const [viewMode, setViewMode] = useState<'snapshot' | 'compare'>('snapshot');

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg border border-slate-200 bg-white px-4 py-3 shadow-sm">
        <div>
          <p className="font-mono text-[10px] font-semibold uppercase tracking-[0.18em] text-slate-400">
            Overview lens
          </p>
          <p className="mt-1 text-sm text-slate-600">Inspect one snapshot or follow changes across versions.</p>
        </div>
        <div role="tablist" aria-label="Overview display mode" className="inline-flex rounded-md border border-slate-200 bg-slate-100 p-1">
          <button
            type="button"
            role="tab"
            aria-selected={viewMode === 'snapshot'}
            onClick={() => setViewMode('snapshot')}
            className={`rounded px-3 py-1.5 text-xs font-semibold transition-colors ${
              viewMode === 'snapshot' ? 'bg-white text-slate-900 shadow-sm' : 'text-slate-500 hover:text-slate-800'
            }`}
          >
            Single snapshot
          </button>
          <button
            type="button"
            role="tab"
            aria-selected={viewMode === 'compare'}
            onClick={() => setViewMode('compare')}
            disabled={props.versions.length < 2}
            className={`rounded px-3 py-1.5 text-xs font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${
              viewMode === 'compare' ? 'bg-[#18252d] text-white shadow-sm' : 'text-slate-500 hover:text-slate-800'
            }`}
          >
            Compare versions
          </button>
        </div>
      </div>
      {viewMode === 'compare' ? (
        <OverviewComparison key={props.workspaceName} workspaceName={props.workspaceName} versions={props.versions} />
      ) : (
        <SingleVersionOverview {...props} />
      )}
    </div>
  );
};

const SingleVersionOverview: React.FC<ClusterOverviewProps> = ({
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
  const [detailTab, setDetailTab] = useState<OverviewDetailTab>('nodes');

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

          <BundleNamespaceCoverage
            bundleContext={report.bundleContext}
            impacts={data.uncollectedNamespaces}
          />

          <OverviewSummaryCards
            summary={data.summary}
            activeTab={detailTab}
            onSelectTab={setDetailTab}
          />

          {/* Detail Tables */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'nodes', label: `Nodes (${data.nodes.length})` },
                  { id: 'cpuModels', label: `CPU Models (${(data.cpuModels ?? []).length})` },
                  { id: 'pods', label: `Unhealthy Pods (${data.unhealthyPods.length})` },
                  { id: 'volumes', label: `Unhealthy Volumes (${data.unhealthyVolumes.length})` },
                  { id: 'vms', label: `Abnormal VMs (${data.abnormalVMs.length})` },
                  { id: 'upgrades', label: `Upgrades (${data.upgrades.length})` },
                  { id: 'events', label: `Warning Events (${data.recentWarningEvents.length})` },
                ] as { id: OverviewDetailTab; label: string }[]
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
                <OverviewNodesTab nodes={data.nodes} onViewResourceYaml={onViewResourceYaml} />
              )}
              {detailTab === 'cpuModels' && (
                <OverviewCPUModelsTab
                  models={data.cpuModels ?? []}
                  defaultModel={data.kubeVirtCPUModel}
                />
              )}
              {detailTab === 'pods' && (
                <OverviewPodsTab pods={data.unhealthyPods} onViewResourceYaml={onViewResourceYaml} />
              )}
              {detailTab === 'volumes' && (
                <OverviewVolumesTab
                  volumes={data.unhealthyVolumes}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'vms' && (
                <OverviewVMsTab
                  vms={data.abnormalVMs}
                  onOpenVM={onOpenVM}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'upgrades' && <OverviewUpgradesTab upgrades={data.upgrades} />}
              {detailTab === 'events' && <OverviewEventsTab events={data.recentWarningEvents} />}
            </div>
          </div>

          {report.warnings && report.warnings.length > 0 && (
            <div className="bg-gray-50 border border-gray-200 rounded-lg p-3 text-xs text-gray-600">
              <span className="font-medium">Collection warnings:</span> {report.warnings.join(' | ')}
            </div>
          )}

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
        </>
      )}
    </div>
  );
};

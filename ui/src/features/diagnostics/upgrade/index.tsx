import React, { useState } from 'react';
import { Loader2, XCircle } from 'lucide-react';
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
import type { ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { UpgradeResourcesTab } from './UpgradeResourcesTab';
import { UpgradeChartsTab } from './UpgradeChartsTab';
import { UpgradePlansTab, UpgradeJobsTab, UpgradeLogsTab } from './UpgradeAuxTabs';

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
                <UpgradeResourcesTab
                  upgrades={data.upgrades}
                  upgradeV2Plans={data.upgradeV2Plans || []}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'charts' && (
                <UpgradeChartsTab
                  managedCharts={data.managedCharts || []}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'plans' && <UpgradePlansTab plans={data.plans} />}
              {detailTab === 'jobs' && <UpgradeJobsTab jobs={data.jobs} />}
              {detailTab === 'logs' && <UpgradeLogsTab logFiles={data.upgradeLogFiles} />}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

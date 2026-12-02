import React, { useState } from 'react';
import { Loader2, XCircle } from 'lucide-react';
import {
  getDiagnosticsNetwork,
  getDiagnosticsNetworkMarkdown,
  getDiagnosticsNetworkApiUrl,
} from '../../../api';
import type { Version } from '../../../types';
import { BundleNamespaceCoverage } from '../shared/BundleNamespaceCoverage';
import { DiagnosticToolbar } from '../shared/DiagnosticToolbar';
import { DiagnosticStatusBanner } from '../shared/DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from '../shared/DiagnosticFindingsPanel';
import { useAutoDiagnostic } from '../shared/utils';
import type { ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import {
  NetworkVlanStatusesTab,
  NetworkClusterNetworksTab,
  NetworkVlanConfigsTab,
  NetworkNADsTab,
} from './NetworkTables';

interface NetworkDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

type NetworkDetailTab = 'vlanStatuses' | 'clusterNetworks' | 'vlanConfigs' | 'nads';

export const NetworkDiagnostics: React.FC<NetworkDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
  onViewResourceYaml,
}) => {
  const { report, loading, error, reload } = useAutoDiagnostic(
    workspaceName,
    selectedVersion,
    getDiagnosticsNetwork,
    'Failed to run network diagnostics'
  );
  const [detailTab, setDetailTab] = useState<NetworkDetailTab>('vlanStatuses');

  const data = report?.data;

  return (
    <div className="space-y-6">
      <DiagnosticToolbar
        versions={versions}
        selectedVersion={selectedVersion}
        onVersionChange={onVersionChange}
        onRun={reload}
        runLabel="Run Network Check"
        loading={loading}
        fetchMarkdown={() => getDiagnosticsNetworkMarkdown(workspaceName, selectedVersion)}
        apiUrl={getDiagnosticsNetworkApiUrl(workspaceName, selectedVersion, 'markdown')}
        markdownSuccessMessage="Copied Network Diagnostics Markdown to clipboard!"
        curlSuccessMessage="Copied Network Diagnostics API cURL to clipboard!"
      />

      {error && (
        <div className="bg-red-50 border border-red-200 rounded-lg p-4 flex items-start gap-3">
          <XCircle className="h-5 w-5 text-red-600 shrink-0 mt-0.5" />
          <div className="text-sm text-red-800">
            <p className="font-medium">Unable to run network diagnostics</p>
            <p className="mt-1 whitespace-pre-wrap">{error}</p>
          </div>
        </div>
      )}

      {loading && !report && (
        <div className="bg-white rounded-lg border border-gray-200 p-10 flex flex-col items-center justify-center text-gray-500">
          <Loader2 className="h-8 w-8 animate-spin text-indigo-600 mb-3" />
          <p className="text-sm font-medium">Inspecting ClusterNetworks, VlanConfigs, VlanStatuses, and NADs...</p>
        </div>
      )}

      {report && data && (
        <>
          <DiagnosticStatusBanner
            status={report.status}
            title={`NETWORK STATUS: ${report.status.toUpperCase()}`}
            summary={report.summary}
          />

          <BundleNamespaceCoverage bundleContext={report.bundleContext} />

          <DiagnosticFindingsPanel
            findings={report.findings}
            counts={report.counts}
          />

          {/* Detail Tables */}
          <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
            <div className="px-5 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
              {(
                [
                  { id: 'vlanStatuses', label: `VlanStatuses (${data.vlanStatuses.length})` },
                  { id: 'clusterNetworks', label: `ClusterNetworks (${data.clusterNetworks.length})` },
                  { id: 'vlanConfigs', label: `VlanConfigs (${data.vlanConfigs.length})` },
                  { id: 'nads', label: `NADs (${data.nads.length})` },
                ] as { id: NetworkDetailTab; label: string }[]
              ).map((t) => (
                <button
                  key={t.id}
                  onClick={() => setDetailTab(t.id)}
                  className={`py-3.5 text-xs font-medium border-b-2 whitespace-nowrap ${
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
              {detailTab === 'vlanStatuses' && (
                <NetworkVlanStatusesTab vlanStatuses={data.vlanStatuses} />
              )}
              {detailTab === 'clusterNetworks' && (
                <NetworkClusterNetworksTab
                  clusterNetworks={data.clusterNetworks}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'vlanConfigs' && (
                <NetworkVlanConfigsTab
                  vlanConfigs={data.vlanConfigs}
                  onViewResourceYaml={onViewResourceYaml}
                />
              )}
              {detailTab === 'nads' && (
                <NetworkNADsTab nads={data.nads} onViewResourceYaml={onViewResourceYaml} />
              )}
            </div>
          </div>
        </>
      )}
    </div>
  );
};

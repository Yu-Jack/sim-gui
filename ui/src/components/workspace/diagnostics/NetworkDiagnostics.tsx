import React, { useState } from 'react';
import { Loader2, XCircle } from 'lucide-react';
import {
  getDiagnosticsNetwork,
  getDiagnosticsNetworkMarkdown,
  getDiagnosticsNetworkApiUrl,
} from '../../../api/client';
import type { Version } from '../../../types';
import { BundleNamespaceCoverage } from './BundleNamespaceCoverage';
import { DiagnosticToolbar } from './DiagnosticToolbar';
import { DiagnosticStatusBanner } from './DiagnosticStatusBanner';
import { DiagnosticFindingsPanel } from './DiagnosticFindingsPanel';
import { useAutoDiagnostic } from './utils';

interface NetworkDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
}

type NetworkDetailTab = 'vlanStatuses' | 'clusterNetworks' | 'vlanConfigs' | 'nads';

export const NetworkDiagnostics: React.FC<NetworkDiagnosticsProps> = ({
  workspaceName,
  versions,
  selectedVersion,
  onVersionChange,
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
            <div className="px-4 border-b border-gray-200 bg-gray-50 flex overflow-x-auto gap-6">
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
              {detailTab === 'vlanStatuses' && (
                data.vlanStatuses.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No VlanStatus resources found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">ClusterNetwork</th>
                        <th className="px-4 py-2.5 text-left">Node</th>
                        <th className="px-4 py-2.5 text-left">VlanConfig</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.vlanStatuses.map((vs) => (
                        <tr key={vs.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{vs.clusterNetwork}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{vs.node}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{vs.vlanConfig || '-'}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${vs.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {vs.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-700">{vs.message || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'clusterNetworks' && (
                data.clusterNetworks.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No ClusterNetworks found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Name</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                        <th className="px-4 py-2.5 text-left">Description / Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.clusterNetworks.map((cn) => (
                        <tr key={cn.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{cn.name}</td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${cn.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {cn.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">{cn.message || cn.description || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'vlanConfigs' && (
                data.vlanConfigs.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No VlanConfigs found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Name</th>
                        <th className="px-4 py-2.5 text-left">ClusterNetwork</th>
                        <th className="px-4 py-2.5 text-left">Uplink NICs</th>
                        <th className="px-4 py-2.5 text-left">Bond / MTU</th>
                        <th className="px-4 py-2.5 text-left">Status</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.vlanConfigs.map((vc) => (
                        <tr key={vc.name}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{vc.name}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{vc.clusterNetwork}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{vc.uplinkNICs?.join(', ') || '-'}</td>
                          <td className="px-4 py-2.5 text-xs text-gray-600">
                            {vc.bondMode || '-'}{vc.mtu ? ` / MTU ${vc.mtu}` : ''}
                          </td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${vc.applied ? 'bg-green-100 text-green-800' : 'bg-yellow-100 text-yellow-800'}`}>
                              {vc.applied ? 'Applied' : 'Failed'}
                            </span>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'nads' && (
                data.nads.length === 0 ? (
                  <div className="p-6 text-center text-sm text-gray-500">No NetworkAttachmentDefinitions found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-4 py-2.5 text-left">Namespace / Name</th>
                        <th className="px-4 py-2.5 text-left">ClusterNetwork</th>
                        <th className="px-4 py-2.5 text-left">Bridge</th>
                        <th className="px-4 py-2.5 text-left">VLAN</th>
                        <th className="px-4 py-2.5 text-left">Config</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.nads.map((n) => (
                        <tr key={`${n.namespace}/${n.name}`}>
                          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                            {n.namespace}/{n.name}
                          </td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{n.clusterNetwork || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{n.bridge || '-'}</td>
                          <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
                            {n.vlanID !== undefined && n.vlanID !== null ? n.vlanID : '-'}
                          </td>
                          <td className="px-4 py-2.5 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${n.validConfig ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {n.validConfig ? 'Valid' : 'Invalid JSON'}
                            </span>
                          </td>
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

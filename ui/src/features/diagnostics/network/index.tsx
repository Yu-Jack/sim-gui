import React, { useState } from 'react';
import { Check, Copy, Loader2, XCircle } from 'lucide-react';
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
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface NetworkDiagnosticsProps {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

type NetworkDetailTab = 'vlanStatuses' | 'clusterNetworks' | 'vlanConfigs' | 'nads';

function formatNADConfig(raw?: string): string {
  if (!raw) return '';
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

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
  const [copiedNadKey, setCopiedNadKey] = useState<string | null>(null);

  const handleCopyConfig = (nadKey: string, config: string) => {
    navigator.clipboard.writeText(formatNADConfig(config));
    setCopiedNadKey(nadKey);
    setTimeout(() => {
      setCopiedNadKey((prev) => (prev === nadKey ? null : prev));
    }, 1500);
  };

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
                data.vlanStatuses.length === 0 ? (
                  <div className="p-8 text-center text-sm text-gray-500">No VlanStatus resources found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-5 py-3 text-left">ClusterNetwork</th>
                        <th className="px-5 py-3 text-left">Node</th>
                        <th className="px-5 py-3 text-left">VlanConfig</th>
                        <th className="px-5 py-3 text-left">Status</th>
                        <th className="px-5 py-3 text-left">Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.vlanStatuses.map((vs) => (
                        <tr key={vs.name}>
                          <td className="px-5 py-3 font-mono text-xs font-medium text-gray-900">{vs.clusterNetwork}</td>
                          <td className="px-5 py-3 font-mono text-xs text-gray-700">{vs.node}</td>
                          <td className="px-5 py-3 font-mono text-xs text-gray-600">{vs.vlanConfig || '-'}</td>
                          <td className="px-5 py-3 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${vs.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {vs.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-5 py-3 text-xs text-gray-700">{vs.message || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'clusterNetworks' && (
                data.clusterNetworks.length === 0 ? (
                  <div className="p-8 text-center text-sm text-gray-500">No ClusterNetworks found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-5 py-3 text-left">Name</th>
                        <th className="px-5 py-3 text-left">Status</th>
                        <th className="px-5 py-3 text-left">Description / Message</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.clusterNetworks.map((cn) => (
                        <tr key={cn.name}>
                          <td className="px-5 py-3 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{ resourceType: 'clusternetworks.network.harvesterhci.io', name: cn.name }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-5 py-3 text-xs">
                            <span className={`px-2 py-0.5 rounded font-medium ${cn.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                              {cn.ready ? 'Ready' : 'NotReady'}
                            </span>
                          </td>
                          <td className="px-5 py-3 text-xs text-gray-600">{cn.message || cn.description || '-'}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )
              )}

              {detailTab === 'vlanConfigs' && (
                data.vlanConfigs.length === 0 ? (
                  <div className="p-8 text-center text-sm text-gray-500">No VlanConfigs found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-5 py-3 text-left">Name</th>
                        <th className="px-5 py-3 text-left">ClusterNetwork</th>
                        <th className="px-5 py-3 text-left">Uplink NICs</th>
                        <th className="px-5 py-3 text-left">Bond / MTU</th>
                        <th className="px-5 py-3 text-left">Status</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.vlanConfigs.map((vc) => (
                        <tr key={vc.name}>
                          <td className="px-5 py-3 font-mono text-xs font-medium text-gray-900">
                            <ResourceYamlLink
                              target={{ resourceType: 'vlanconfigs.network.harvesterhci.io', name: vc.name }}
                              onOpen={onViewResourceYaml}
                            />
                          </td>
                          <td className="px-5 py-3 font-mono text-xs text-gray-700">{vc.clusterNetwork}</td>
                          <td className="px-5 py-3 font-mono text-xs text-gray-600">{vc.uplinkNICs?.join(', ') || '-'}</td>
                          <td className="px-5 py-3 text-xs text-gray-600">
                            {vc.bondMode || '-'}{vc.mtu ? ` / MTU ${vc.mtu}` : ''}
                          </td>
                          <td className="px-5 py-3 text-xs">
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
                  <div className="p-8 text-center text-sm text-gray-500">No NetworkAttachmentDefinitions found.</div>
                ) : (
                  <table className="min-w-full divide-y divide-gray-200 text-sm">
                    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
                      <tr>
                        <th className="px-5 py-3 text-left">Namespace / Name</th>
                        <th className="px-5 py-3 text-left">ClusterNetwork</th>
                        <th className="px-5 py-3 text-left">Bridge</th>
                        <th className="px-5 py-3 text-left">VLAN</th>
                        <th className="px-5 py-3 text-left">Config</th>
                      </tr>
                    </thead>
                    <tbody className="divide-y divide-gray-100">
                      {data.nads.map((n) => {
                        const nadKey = `${n.namespace}/${n.name}`;
                        const formattedConfig = formatNADConfig(n.config);
                        return (
                          <React.Fragment key={nadKey}>
                            <tr>
                              <td className="px-5 py-3 font-mono text-xs font-medium text-gray-900">
                                <ResourceYamlLink
                                  target={{
                                    resourceType: 'network-attachment-definitions.k8s.cni.cncf.io',
                                    namespace: n.namespace,
                                    name: n.name,
                                    label: `NAD ${nadKey}`,
                                  }}
                                  onOpen={onViewResourceYaml}
                                >
                                  {nadKey}
                                </ResourceYamlLink>
                              </td>
                              <td className="px-5 py-3 font-mono text-xs text-gray-700">{n.clusterNetwork || '-'}</td>
                              <td className="px-5 py-3 font-mono text-xs text-gray-600">{n.bridge || '-'}</td>
                              <td className="px-5 py-3 font-mono text-xs text-gray-700">
                                {n.vlanID !== undefined && n.vlanID !== null ? n.vlanID : '-'}
                              </td>
                              <td className="px-5 py-3 text-xs">
                                <span className={`px-2 py-0.5 rounded font-medium ${n.validConfig ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'}`}>
                                  {n.validConfig ? 'Valid' : 'Invalid JSON'}
                                </span>
                              </td>
                            </tr>
                            {formattedConfig && (
                              <tr className="bg-gray-50/70">
                                <td colSpan={5} className="px-5 pt-2 pb-4">
                                  <div className="flex items-center justify-between mb-1.5">
                                    <span className="text-[11px] font-semibold uppercase tracking-wide text-gray-500">
                                      spec.config
                                    </span>
                                    <button
                                      type="button"
                                      onClick={() => handleCopyConfig(nadKey, n.config || '')}
                                      className="inline-flex items-center gap-1 px-2 py-0.5 text-[11px] font-medium text-gray-600 hover:text-indigo-600 bg-white border border-gray-200 rounded transition-colors"
                                      title="Copy spec.config"
                                    >
                                      {copiedNadKey === nadKey ? (
                                        <>
                                          <Check className="h-3 w-3 text-green-600" />
                                          Copied
                                        </>
                                      ) : (
                                        <>
                                          <Copy className="h-3 w-3" />
                                          Copy
                                        </>
                                      )}
                                    </button>
                                  </div>
                                  <pre
                                    className={`text-xs font-mono rounded-md p-3 overflow-x-auto whitespace-pre-wrap break-all border ${
                                      n.validConfig
                                        ? 'bg-white border-gray-200 text-gray-800'
                                        : 'bg-red-50/60 border-red-200 text-red-900'
                                    }`}
                                  >
                                    {formattedConfig}
                                  </pre>
                                </td>
                              </tr>
                            )}
                          </React.Fragment>
                        );
                      })}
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

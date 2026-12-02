import React, { useState } from 'react';
import { Check, Copy } from 'lucide-react';
import type {
  VlanStatusInfo,
  ClusterNetworkInfo,
  VlanConfigInfo,
  NADInfo,
} from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

function formatNADConfig(raw?: string): string {
  if (!raw) return '';
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

export const NetworkVlanStatusesTab: React.FC<{ vlanStatuses: VlanStatusInfo[] }> = ({
  vlanStatuses,
}) => {
  if (vlanStatuses.length === 0) {
    return <div className="p-8 text-center text-sm text-gray-500">No VlanStatus resources found.</div>;
  }

  return (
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
        {vlanStatuses.map((vs) => (
          <tr key={vs.name}>
            <td className="px-5 py-3 font-mono text-xs font-medium text-gray-900">
              {vs.clusterNetwork}
            </td>
            <td className="px-5 py-3 font-mono text-xs text-gray-700">{vs.node}</td>
            <td className="px-5 py-3 font-mono text-xs text-gray-600">{vs.vlanConfig || '-'}</td>
            <td className="px-5 py-3 text-xs">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  vs.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                }`}
              >
                {vs.ready ? 'Ready' : 'NotReady'}
              </span>
            </td>
            <td className="px-5 py-3 text-xs text-gray-700">{vs.message || '-'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

export const NetworkClusterNetworksTab: React.FC<{
  clusterNetworks: ClusterNetworkInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}> = ({ clusterNetworks, onViewResourceYaml }) => {
  if (clusterNetworks.length === 0) {
    return <div className="p-8 text-center text-sm text-gray-500">No ClusterNetworks found.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-5 py-3 text-left">Name</th>
          <th className="px-5 py-3 text-left">Status</th>
          <th className="px-5 py-3 text-left">Description / Message</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {clusterNetworks.map((cn) => (
          <tr key={cn.name}>
            <td className="px-5 py-3 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{ resourceType: 'clusternetworks.network.harvesterhci.io', name: cn.name }}
                onOpen={onViewResourceYaml}
              />
            </td>
            <td className="px-5 py-3 text-xs">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  cn.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                }`}
              >
                {cn.ready ? 'Ready' : 'NotReady'}
              </span>
            </td>
            <td className="px-5 py-3 text-xs text-gray-600">
              {cn.message || cn.description || '-'}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

export const NetworkVlanConfigsTab: React.FC<{
  vlanConfigs: VlanConfigInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}> = ({ vlanConfigs, onViewResourceYaml }) => {
  if (vlanConfigs.length === 0) {
    return <div className="p-8 text-center text-sm text-gray-500">No VlanConfigs found.</div>;
  }

  return (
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
        {vlanConfigs.map((vc) => (
          <tr key={vc.name}>
            <td className="px-5 py-3 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{ resourceType: 'vlanconfigs.network.harvesterhci.io', name: vc.name }}
                onOpen={onViewResourceYaml}
              />
            </td>
            <td className="px-5 py-3 font-mono text-xs text-gray-700">{vc.clusterNetwork}</td>
            <td className="px-5 py-3 font-mono text-xs text-gray-600">
              {vc.uplinkNICs?.join(', ') || '-'}
            </td>
            <td className="px-5 py-3 text-xs text-gray-600">
              {vc.bondMode || '-'}
              {vc.mtu ? ` / MTU ${vc.mtu}` : ''}
            </td>
            <td className="px-5 py-3 text-xs">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  vc.applied ? 'bg-green-100 text-green-800' : 'bg-yellow-100 text-yellow-800'
                }`}
              >
                {vc.applied ? 'Applied' : 'Failed'}
              </span>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

export const NetworkNADsTab: React.FC<{
  nads: NADInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}> = ({ nads, onViewResourceYaml }) => {
  const [copiedNadKey, setCopiedNadKey] = useState<string | null>(null);

  const handleCopyConfig = (nadKey: string, config: string) => {
    navigator.clipboard.writeText(formatNADConfig(config));
    setCopiedNadKey(nadKey);
    setTimeout(() => {
      setCopiedNadKey((prev) => (prev === nadKey ? null : prev));
    }, 1500);
  };

  if (nads.length === 0) {
    return (
      <div className="p-8 text-center text-sm text-gray-500">
        No NetworkAttachmentDefinitions found.
      </div>
    );
  }

  return (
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
        {nads.map((n) => {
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
                <td className="px-5 py-3 font-mono text-xs text-gray-700">
                  {n.clusterNetwork || '-'}
                </td>
                <td className="px-5 py-3 font-mono text-xs text-gray-600">{n.bridge || '-'}</td>
                <td className="px-5 py-3 font-mono text-xs text-gray-700">
                  {n.vlanID !== undefined && n.vlanID !== null ? n.vlanID : '-'}
                </td>
                <td className="px-5 py-3 text-xs">
                  <span
                    className={`px-2 py-0.5 rounded font-medium ${
                      n.validConfig ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                    }`}
                  >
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
  );
};

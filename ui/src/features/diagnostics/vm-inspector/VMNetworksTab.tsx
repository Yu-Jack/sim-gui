import React from 'react';
import type { VMNetworkInfo } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface VMNetworksTabProps {
  vmNamespace: string;
  networks: VMNetworkInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const VMNetworksTab: React.FC<VMNetworksTabProps> = ({
  vmNamespace,
  networks,
  onViewResourceYaml,
}) => {
  if (networks.length === 0) {
    return <div className="p-6 text-center text-sm text-gray-500">No networks defined on this VM.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Name</th>
          <th className="px-4 py-2.5 text-left">Type</th>
          <th className="px-4 py-2.5 text-left">Multus NAD</th>
          <th className="px-4 py-2.5 text-left">Bridge / VLAN</th>
          <th className="px-4 py-2.5 text-left">IP Address</th>
          <th className="px-4 py-2.5 text-left">MAC</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {networks.map((n) => (
          <tr key={n.name}>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{n.name}</td>
            <td className="px-4 py-2.5 text-xs text-gray-600">{n.type}</td>
            <td className="px-4 py-2.5 font-mono text-xs">
              {n.multusNetworkName ? (
                (() => {
                  const nadParts = n.multusNetworkName.includes('/')
                    ? n.multusNetworkName.split('/', 2)
                    : [vmNamespace, n.multusNetworkName];
                  const canViewNad =
                    n.nadStatus !== 'not_collected' &&
                    n.nadStatus !== 'missing' &&
                    n.nadExists !== false;
                  return (
                    <span
                      className={
                        n.nadStatus === 'not_collected'
                          ? 'text-blue-700'
                          : n.nadStatus === 'missing' || n.nadExists === false
                          ? 'text-red-700 font-semibold'
                          : 'text-gray-800'
                      }
                    >
                      <ResourceYamlLink
                        target={{
                          resourceType: 'network-attachment-definitions.k8s.cni.cncf.io',
                          namespace: nadParts[0],
                          name: nadParts[1],
                          label: `NAD ${nadParts[0]}/${nadParts[1]}`,
                        }}
                        onOpen={canViewNad ? onViewResourceYaml : undefined}
                      >
                        {n.multusNetworkName}
                      </ResourceYamlLink>
                      {n.nadStatus === 'not_collected'
                        ? ' (Namespace not collected in bundle)'
                        : n.nadStatus === 'missing' || n.nadExists === false
                        ? ' (Missing!)'
                        : ''}
                    </span>
                  );
                })()
              ) : (
                '-'
              )}
            </td>
            <td className="px-4 py-2.5 text-xs text-gray-600">
              {n.bridge || '-'}
              {n.vlanID !== undefined && n.vlanID !== null ? ` (VLAN ${n.vlanID})` : ''}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{n.ipAddress || '-'}</td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{n.mac || '-'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

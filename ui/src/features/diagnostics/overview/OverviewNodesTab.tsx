import React from 'react';
import type { NodeOverview } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface OverviewNodesTabProps {
  nodes: NodeOverview[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const OverviewNodesTab: React.FC<OverviewNodesTabProps> = ({
  nodes,
  onViewResourceYaml,
}) => (
  <table className="min-w-full divide-y divide-gray-200 text-sm">
    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
      <tr>
        <th className="px-4 py-2.5 text-left">Node</th>
        <th className="px-4 py-2.5 text-left">Status</th>
        <th className="px-4 py-2.5 text-left">Roles</th>
        <th className="px-4 py-2.5 text-left">Kubelet</th>
        <th className="px-4 py-2.5 text-left">OS Image</th>
        <th className="px-4 py-2.5 text-left">Kernel</th>
        <th className="px-4 py-2.5 text-left">Pressures / Taints</th>
      </tr>
    </thead>
    <tbody className="divide-y divide-gray-100">
      {nodes.map((n) => (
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
          <td className="px-4 py-2.5 text-xs text-gray-600 whitespace-nowrap">{n.osImage || '-'}</td>
          <td className="px-4 py-2.5 font-mono text-xs text-gray-600 whitespace-nowrap">
            {n.kernelVersion || '-'}
          </td>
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
);

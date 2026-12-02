import React from 'react';
import type { UnhealthyVolume } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface OverviewVolumesTabProps {
  volumes: UnhealthyVolume[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const OverviewVolumesTab: React.FC<OverviewVolumesTabProps> = ({
  volumes,
  onViewResourceYaml,
}) => {
  if (volumes.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        No degraded or faulted Longhorn volumes.
      </div>
    );
  }

  return (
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
        {volumes.map((v) => (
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
  );
};

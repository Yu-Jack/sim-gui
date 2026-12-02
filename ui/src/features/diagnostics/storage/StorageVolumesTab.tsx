import React from 'react';
import type { StorageVolumeInfo } from '../../../api';
import type { VMSelection } from '../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface StorageVolumesTabProps {
  volumes: StorageVolumeInfo[];
  onOpenVM?: (selection: VMSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const StorageVolumesTab: React.FC<StorageVolumesTabProps> = ({
  volumes,
  onOpenVM,
  onViewResourceYaml,
}) => {
  if (volumes.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        No Longhorn volumes match this filter.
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
          <th className="px-4 py-2.5 text-left">Replicas (Run/Spec)</th>
          <th className="px-4 py-2.5 text-left">Node</th>
          <th className="px-4 py-2.5 text-left">PVC</th>
          <th className="px-4 py-2.5 text-left">VM</th>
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
                  v.robustness.toLowerCase() === 'healthy'
                    ? 'bg-green-100 text-green-800'
                    : v.robustness.toLowerCase() === 'faulted'
                    ? 'bg-red-100 text-red-800'
                    : v.robustness.toLowerCase() === 'degraded'
                    ? 'bg-yellow-100 text-yellow-800'
                    : 'bg-gray-100 text-gray-700'
                }`}
              >
                {v.robustness || '-'}
              </span>
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
              {v.runningReplicas}/{v.numberOfReplicas}
              {v.failedReplicas > 0 && (
                <span className="ml-1 text-red-600">({v.failedReplicas} failed)</span>
              )}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{v.currentNodeID || '-'}</td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
              {v.pvcName ? (
                <ResourceYamlLink
                  target={{
                    resourceType: 'pvc',
                    namespace: v.pvcNamespace || 'default',
                    name: v.pvcName,
                  }}
                  onOpen={onViewResourceYaml}
                >
                  {v.pvcNamespace}/{v.pvcName}
                </ResourceYamlLink>
              ) : (
                '-'
              )}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs">
              {v.vmName ? (
                onOpenVM ? (
                  <button
                    type="button"
                    onClick={() =>
                      onOpenVM({
                        namespace: v.vmNamespace || v.pvcNamespace || 'default',
                        vmName: v.vmName!,
                      })
                    }
                    className="text-indigo-700 hover:underline text-left"
                  >
                    {v.vmNamespace}/{v.vmName} →
                  </button>
                ) : (
                  `${v.vmNamespace}/${v.vmName}`
                )
              ) : (
                <span className="text-gray-400">-</span>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

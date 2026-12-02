import React from 'react';
import type { LonghornDiskInfo } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { formatBytes } from '../../../utils/format';

interface StorageDisksTabProps {
  disks: LonghornDiskInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const StorageDisksTab: React.FC<StorageDisksTabProps> = ({
  disks,
  onViewResourceYaml,
}) => {
  if (disks.length === 0) {
    return <div className="p-6 text-center text-sm text-gray-500">No Longhorn node disks found.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Node</th>
          <th className="px-4 py-2.5 text-left">Disk / Path</th>
          <th className="px-4 py-2.5 text-left">Status</th>
          <th className="px-4 py-2.5 text-left">Available / Max</th>
          <th className="px-4 py-2.5 text-right">Used %</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {disks.map((d) => (
          <tr key={`${d.nodeName}/${d.diskName}`}>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{
                  resourceType: 'nodes.longhorn.io',
                  namespace: 'longhorn-system',
                  name: d.nodeName,
                  label: `Longhorn Node ${d.nodeName}`,
                }}
                onOpen={onViewResourceYaml}
              />
            </td>
            <td className="px-4 py-2.5 text-xs">
              <div className="font-mono text-gray-900">{d.diskName}</div>
              <div className="text-gray-500 font-mono text-[11px]">{d.path}</div>
            </td>
            <td className="px-4 py-2.5 text-xs space-x-1">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  d.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                }`}
              >
                {d.ready ? 'Ready' : 'NotReady'}
              </span>
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  d.schedulable ? 'bg-blue-100 text-blue-800' : 'bg-yellow-100 text-yellow-800'
                }`}
              >
                {d.schedulable ? 'Schedulable' : 'Unschedulable'}
              </span>
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
              {formatBytes(d.storageAvailable)} / {formatBytes(d.storageMaximum)}
            </td>
            <td className="px-4 py-2.5 text-right font-mono text-xs font-semibold">
              <span
                className={
                  d.usedPercent >= 95
                    ? 'text-red-600'
                    : d.usedPercent >= 85
                    ? 'text-yellow-700'
                    : 'text-gray-800'
                }
              >
                {d.usedPercent.toFixed(1)}%
              </span>
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

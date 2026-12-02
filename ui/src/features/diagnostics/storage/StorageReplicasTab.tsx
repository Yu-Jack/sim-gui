import React from 'react';
import type { FailedReplicaInfo } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface StorageReplicasTabProps {
  replicas: FailedReplicaInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const StorageReplicasTab: React.FC<StorageReplicasTabProps> = ({
  replicas,
  onViewResourceYaml,
}) => {
  if (replicas.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">No failed Longhorn replicas.</div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Replica</th>
          <th className="px-4 py-2.5 text-left">Volume</th>
          <th className="px-4 py-2.5 text-left">Node</th>
          <th className="px-4 py-2.5 text-left">Desire → Current</th>
          <th className="px-4 py-2.5 text-left">Instance Manager</th>
          <th className="px-4 py-2.5 text-left">Failed At</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {replicas.map((r) => (
          <tr key={r.name}>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{
                  resourceType: 'replicas.longhorn.io',
                  namespace: 'longhorn-system',
                  name: r.name,
                }}
                onOpen={onViewResourceYaml}
              />
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{r.volumeName}</td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{r.nodeID || '-'}</td>
            <td className="px-4 py-2.5 text-xs text-red-700 font-medium">
              {r.desireState ? `${r.desireState} → ` : ''}
              {r.currentState}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
              {r.instanceManagerName || '-'}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-500">{r.failedAt || '-'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

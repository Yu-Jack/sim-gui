import React from 'react';
import type { UnboundPVCInfo } from '../../../api';

interface StoragePVCsTabProps {
  pvcs: UnboundPVCInfo[];
}

export const StoragePVCsTab: React.FC<StoragePVCsTabProps> = ({ pvcs }) => {
  if (pvcs.length === 0) {
    return <div className="p-6 text-center text-sm text-gray-500">All PVCs are Bound.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Namespace</th>
          <th className="px-4 py-2.5 text-left">PVC</th>
          <th className="px-4 py-2.5 text-left">Phase</th>
          <th className="px-4 py-2.5 text-left">StorageClass</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {pvcs.map((p) => (
          <tr key={`${p.namespace}/${p.name}`}>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.namespace}</td>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{p.name}</td>
            <td className="px-4 py-2.5 text-xs">
              <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">
                {p.phase}
              </span>
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.storageClass || '-'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

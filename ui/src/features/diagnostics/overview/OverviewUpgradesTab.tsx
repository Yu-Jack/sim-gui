import React from 'react';
import { ArrowUpCircle } from 'lucide-react';
import type { UpgradeOverview } from '../../../api';

interface OverviewUpgradesTabProps {
  upgrades: UpgradeOverview[];
}

export const OverviewUpgradesTab: React.FC<OverviewUpgradesTabProps> = ({ upgrades }) => {
  if (upgrades.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        No Harvester Upgrade resources found.
      </div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Upgrade</th>
          <th className="px-4 py-2.5 text-left">Target Version</th>
          <th className="px-4 py-2.5 text-left">State</th>
          <th className="px-4 py-2.5 text-left">Message</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {upgrades.map((u) => (
          <tr key={`${u.namespace}/${u.name}`}>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900 flex items-center gap-1.5">
              <ArrowUpCircle className="h-4 w-4 text-indigo-500" />
              {u.name}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{u.version}</td>
            <td className="px-4 py-2.5 text-xs">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  u.failed
                    ? 'bg-red-100 text-red-800'
                    : u.completed
                    ? 'bg-green-100 text-green-800'
                    : 'bg-blue-100 text-blue-800'
                }`}
              >
                {u.state}
              </span>
            </td>
            <td className="px-4 py-2.5 text-xs text-gray-700">{u.message || '-'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

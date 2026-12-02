import React from 'react';
import type { WarningEventOverview } from '../../../api';

interface OverviewEventsTabProps {
  events: WarningEventOverview[];
}

export const OverviewEventsTab: React.FC<OverviewEventsTabProps> = ({ events }) => {
  if (events.length === 0) {
    return <div className="p-6 text-center text-sm text-gray-500">No Warning events found.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Last Seen</th>
          <th className="px-4 py-2.5 text-left">Reason</th>
          <th className="px-4 py-2.5 text-left">Object</th>
          <th className="px-4 py-2.5 text-right">Count</th>
          <th className="px-4 py-2.5 text-left">Message</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {events.map((e, idx) => (
          <tr key={idx}>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-500 whitespace-nowrap">
              {e.lastTimestamp}
            </td>
            <td className="px-4 py-2.5 text-xs font-medium text-yellow-800 whitespace-nowrap">
              {e.reason}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700 whitespace-nowrap">
              {e.involvedKind}/{e.involvedName}
            </td>
            <td className="px-4 py-2.5 text-right font-mono text-xs text-gray-700">{e.count}</td>
            <td className="px-4 py-2.5 text-xs text-gray-700 break-words max-w-xl">{e.message}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

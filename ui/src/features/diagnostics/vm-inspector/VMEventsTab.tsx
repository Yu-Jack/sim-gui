import React from 'react';
import type { VMEventInfo } from '../../../api';

interface VMEventsTabProps {
  events: VMEventInfo[];
}

export const VMEventsTab: React.FC<VMEventsTabProps> = ({ events }) => {
  if (events.length === 0) {
    return <div className="p-6 text-center text-sm text-gray-500">No events associated with this VM.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Last Seen</th>
          <th className="px-4 py-2.5 text-left">Type / Reason</th>
          <th className="px-4 py-2.5 text-left">Object</th>
          <th className="px-4 py-2.5 text-right">Count</th>
          <th className="px-4 py-2.5 text-left">Message</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {events.map((e, idx) => (
          <tr key={idx}>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-500 whitespace-nowrap">{e.lastTimestamp}</td>
            <td className="px-4 py-2.5 text-xs whitespace-nowrap">
              <span
                className={`px-1.5 py-0.5 rounded font-medium mr-1.5 ${
                  e.type === 'Warning' ? 'bg-yellow-100 text-yellow-800' : 'bg-gray-100 text-gray-700'
                }`}
              >
                {e.type}
              </span>
              <span className="font-medium text-gray-900">{e.reason}</span>
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700 whitespace-nowrap">
              {e.involvedKind}/{e.involvedName}
            </td>
            <td className="px-4 py-2.5 text-right font-mono text-xs">{e.count}</td>
            <td className="px-4 py-2.5 text-xs text-gray-700 break-words max-w-xl">{e.message}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

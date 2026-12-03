import React from 'react';
import { CheckCircle2, XCircle } from 'lucide-react';
import type { NodeSchedulingResult, SchedulingMismatch } from '../api';
import { formatSchedulingMismatch } from '../utils/scheduling';

interface SchedulingNodeTableProps {
  nodes: NodeSchedulingResult[];
  blockingOnAllNodes?: SchedulingMismatch[];
}

/** Per-node table of hard scheduling constraints (nodeSelector, required affinity, taints, cordon). */
export const SchedulingNodeTable: React.FC<SchedulingNodeTableProps> = ({ nodes, blockingOnAllNodes }) => (
  <div className="space-y-2">
    {blockingOnAllNodes && blockingOnAllNodes.length > 0 && (
      <div className="bg-red-50 border-l-4 border-red-400 px-4 py-2 text-sm text-red-800">
        <span className="font-semibold">Blocking on every node:</span>
        <ul className="mt-1 list-disc list-inside font-mono text-xs space-y-0.5">
          {blockingOnAllNodes.map((m, i) => (
            <li key={i} className="break-all">{formatSchedulingMismatch(m)}</li>
          ))}
        </ul>
      </div>
    )}
    <table className="min-w-full divide-y divide-gray-100 text-sm border">
      <thead className="bg-gray-50/50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2 text-left">Node</th>
          <th className="px-4 py-2 text-left">Fits</th>
          <th className="px-4 py-2 text-left">Unsatisfied Constraints</th>
          <th className="px-4 py-2 text-left">Ignored Taints</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {nodes.map((n) => (
          <tr key={n.nodeName} className={n.fits ? '' : 'bg-red-50/40'}>
            <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{n.nodeName}</td>
            <td className="px-4 py-2">
              {n.fits ? (
                <CheckCircle2 className="h-4 w-4 text-green-600" aria-label="fits" />
              ) : (
                <XCircle className="h-4 w-4 text-red-600" aria-label="does not fit" />
              )}
            </td>
            <td className="px-4 py-2 font-mono text-xs text-red-700">
              {n.mismatches && n.mismatches.length > 0 ? (
                <ul className="space-y-0.5">
                  {n.mismatches.map((m, i) => (
                    <li key={i} className="break-all">{formatSchedulingMismatch(m)}</li>
                  ))}
                </ul>
              ) : (
                <span className="text-gray-400">-</span>
              )}
            </td>
            <td
              className="px-4 py-2 font-mono text-xs text-gray-500"
              title="Skipped because the node reports Ready=True (typical for simulator-replayed nodes)"
            >
              {n.ignoredTaints && n.ignoredTaints.length > 0 ? n.ignoredTaints.join(', ') : '-'}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  </div>
);

import React from 'react';
import type { LastReplicaBlocker, BlockingPDB, DrainCheckStatus } from '../../../api';
import type { VMSelection } from '../../../types';

interface DrainBlockersTabProps {
  blockers: LastReplicaBlocker[];
  check: DrainCheckStatus;
  onOpenVM: (selection: VMSelection) => void;
  onOpenStorage: (volumeName?: string) => void;
}

export const DrainBlockersTab: React.FC<DrainBlockersTabProps> = ({
  blockers,
  check,
  onOpenVM,
  onOpenStorage,
}) => {
  if (blockers.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        {check.complete
          ? 'No potential last-replica risks found in the available data.'
          : 'Last-replica check incomplete; absence of risks cannot be confirmed.'}
      </div>
    );
  }

  return (
    <>
      <p className="px-4 py-3 text-xs text-gray-600">
        Potential risks only: the available data has one running, non-failed replica on the VM node.
        Verify Longhorn health; this does not confirm a blocked drain.
      </p>
      <table className="min-w-full divide-y divide-gray-200 text-sm">
        <thead className="bg-gray-50 text-xs uppercase text-gray-500">
          <tr>
            <th className="px-4 py-2.5 text-left">Node</th>
            <th className="px-4 py-2.5 text-left">VM</th>
            <th className="px-4 py-2.5 text-left">PVC</th>
            <th className="px-4 py-2.5 text-left">Longhorn Volume</th>
            <th className="px-4 py-2.5 text-left">Node context</th>
            <th className="px-4 py-2.5 text-left">Actions</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {blockers.map((b, i) => (
            <tr key={i}>
              <td className="px-4 py-2.5 font-mono text-xs font-medium text-red-700">{b.nodeName}</td>
              <td className="px-4 py-2.5 font-mono text-xs text-gray-900">
                {b.vmNamespace}/{b.vmName}
              </td>
              <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{b.pvcName}</td>
              <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{b.longhornVolume}</td>
              <td className="px-4 py-2.5 text-xs">
                {b.onTargetNode ? 'Selected / cordoned / draining' : 'Not selected or draining'}
              </td>
              <td className="px-4 py-2.5">
                <span className="inline-flex flex-wrap gap-2">
                  <button
                    type="button"
                    onClick={() => onOpenVM({ namespace: b.vmNamespace, vmName: b.vmName })}
                    className="text-xs font-medium text-indigo-700 hover:underline"
                  >
                    Inspect VM
                  </button>
                  <button
                    type="button"
                    onClick={() => onOpenStorage(b.longhornVolume)}
                    className="text-xs font-medium text-indigo-700 hover:underline"
                  >
                    Storage / Longhorn
                  </button>
                </span>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
};

interface DrainPDBsTabProps {
  pdbs: BlockingPDB[];
  check: DrainCheckStatus;
}

export const DrainPDBsTab: React.FC<DrainPDBsTabProps> = ({ pdbs, check }) => {
  if (pdbs.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        {check.complete
          ? 'No zero-disruption PodDisruptionBudgets found in the available data.'
          : 'PDB check incomplete; absence of risks cannot be confirmed.'}
      </div>
    );
  }

  return (
    <>
      <p className="px-4 py-3 text-xs text-gray-600">
        Healthy / Desired shows healthy pods versus the required number. Zero allowed disruptions
        may affect eviction of matching pods; it does not confirm a blocked drain.
      </p>
      <table className="min-w-full divide-y divide-gray-200 text-sm">
        <thead className="bg-gray-50 text-xs uppercase text-gray-500">
          <tr>
            <th className="px-4 py-2.5 text-left">Namespace / PDB</th>
            <th className="px-4 py-2.5 text-left">Healthy / Desired</th>
            <th className="px-4 py-2.5 text-right">Expected Pods</th>
            <th className="px-4 py-2.5 text-right">Disruptions Allowed</th>
            <th className="px-4 py-2.5 text-left">Matching nodes</th>
            <th className="px-4 py-2.5 text-left">Selected / draining nodes</th>
          </tr>
        </thead>
        <tbody className="divide-y divide-gray-100">
          {pdbs.map((p) => (
            <tr key={`${p.namespace}/${p.name}`}>
              <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                {p.namespace}/{p.name}
              </td>
              <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
                {p.currentHealthy} / {p.desiredHealthy}
              </td>
              <td className="px-4 py-2.5 text-right font-mono text-xs">{p.expectedPods}</td>
              <td className="px-4 py-2.5 text-right font-mono text-xs text-red-600 font-semibold">
                {p.disruptionsAllowed}
              </td>
              <td className="px-4 py-2.5 text-xs">{p.matchingNodes.join(', ') || '—'}</td>
              <td className="px-4 py-2.5 text-xs">{p.targetNodes.join(', ') || '—'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
};

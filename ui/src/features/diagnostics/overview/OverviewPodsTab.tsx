import React from 'react';
import type { UnhealthyPod } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface OverviewPodsTabProps {
  pods: UnhealthyPod[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const OverviewPodsTab: React.FC<OverviewPodsTabProps> = ({
  pods,
  onViewResourceYaml,
}) => {
  if (pods.length === 0) {
    return <div className="p-6 text-center text-sm text-gray-500">All pods are healthy.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Namespace</th>
          <th className="px-4 py-2.5 text-left">Pod</th>
          <th className="px-4 py-2.5 text-left">Ready</th>
          <th className="px-4 py-2.5 text-left">Reason / Phase</th>
          <th className="px-4 py-2.5 text-right">Restarts</th>
          <th className="px-4 py-2.5 text-left">Last Restart</th>
          <th className="px-4 py-2.5 text-left">Node</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {pods.map((p) => (
          <tr key={`${p.namespace}/${p.name}`}>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.namespace}</td>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{ resourceType: 'pod', namespace: p.namespace, name: p.name }}
                onOpen={onViewResourceYaml}
              />
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.readyCount}</td>
            <td className="px-4 py-2.5 text-xs">
              <span className="px-2 py-0.5 rounded bg-red-100 text-red-800 font-medium">{p.reason}</span>
            </td>
            <td className="px-4 py-2.5 text-right font-mono text-xs text-gray-900">{p.restarts}</td>
            <td
              className="px-4 py-2.5 text-xs text-gray-600 whitespace-nowrap"
              title={p.lastRestartReason || undefined}
            >
              {p.lastRestartAt ? (
                <>
                  <span className="font-mono">{p.lastRestartAt}</span>
                  {p.lastRestartAge && (
                    <span className="block text-gray-400">{p.lastRestartAge}</span>
                  )}
                </>
              ) : (
                '-'
              )}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{p.nodeName || '-'}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

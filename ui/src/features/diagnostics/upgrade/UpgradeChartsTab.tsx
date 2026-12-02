import React from 'react';
import type { ManagedChartInfo } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface UpgradeChartsTabProps {
  managedCharts: ManagedChartInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const UpgradeChartsTab: React.FC<UpgradeChartsTabProps> = ({
  managedCharts,
  onViewResourceYaml,
}) => {
  if (managedCharts.length === 0) {
    return (
      <div className="p-4 text-center text-sm text-gray-500">
        No ManagedCharts found in fleet-local.
      </div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2 text-left">ManagedChart</th>
          <th className="px-4 py-2 text-left">Status</th>
          <th className="px-4 py-2 text-left">Ready</th>
          <th className="px-4 py-2 text-left">Non-Ready Resources / Message</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {managedCharts.map((mc) => (
          <tr key={mc.name}>
            <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{
                  resourceType: 'managedcharts.management.cattle.io',
                  namespace: 'fleet-local',
                  name: mc.name,
                }}
                onOpen={onViewResourceYaml}
              />
            </td>
            <td className="px-4 py-2 text-xs">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  mc.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                }`}
              >
                {mc.ready ? 'Ready' : 'NotReady'}
              </span>
            </td>
            <td className="px-4 py-2 font-mono text-xs text-gray-600">
              {mc.readyCount}/{mc.desiredReady}
            </td>
            <td className="px-4 py-2 text-xs text-gray-700">
              {(mc.nonReadyResources || []).length > 0 ? (
                <ul className="space-y-0.5">
                  {mc.nonReadyResources.map((nr, i) => (
                    <li key={i} className="font-mono">
                      {nr.kind}/{nr.namespace ? `${nr.namespace}/` : ''}
                      {nr.name}
                      {nr.message ? `: ${nr.message}` : ''}
                    </li>
                  ))}
                </ul>
              ) : (
                mc.message || '-'
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

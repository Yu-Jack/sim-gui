import React from 'react';
import { Cpu } from 'lucide-react';
import type { CPUModelCompatibility } from '../../../api';

interface OverviewCPUModelsTabProps {
  models: CPUModelCompatibility[];
  defaultModel?: string;
}

export const OverviewCPUModelsTab: React.FC<OverviewCPUModelsTabProps> = ({
  models,
  defaultModel,
}) => {
  if (models.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        {defaultModel
          ? 'No named CPU models are in use.'
          : 'KubeVirt cpuModel is not set (host-model); no named CPU models are in use.'}
      </div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">CPU Model</th>
          <th className="px-4 py-2.5 text-left">Source</th>
          <th className="px-4 py-2.5 text-left">Supported Nodes</th>
          <th className="px-4 py-2.5 text-left">Unsupported Nodes</th>
          <th className="px-4 py-2.5 text-right">VMs</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {models.map((model) => {
          const m = {
            ...model,
            supportedNodes: model.supportedNodes ?? [],
            unsupportedNodes: model.unsupportedNodes ?? [],
            vmNames: model.vmNames ?? [],
          };
          const total = m.supportedNodes.length + m.unsupportedNodes.length;
          const tone =
            m.unsupportedNodes.length === 0
              ? 'bg-green-100 text-green-800'
              : m.supportedNodes.length === 0 && m.vms > 0
              ? 'bg-red-100 text-red-800'
              : 'bg-yellow-100 text-yellow-800';
          const more = m.vms - m.vmNames.length;
          return (
            <tr key={m.model}>
              <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
                <span className="flex items-center gap-1.5">
                  <Cpu className="h-4 w-4 text-indigo-500" />
                  {m.model}
                </span>
              </td>
              <td className="px-4 py-2.5 text-xs text-gray-700">
                {m.isDefault ? 'KubeVirt default' : 'VM spec'}
              </td>
              <td className="px-4 py-2.5 text-xs">
                <span className={`px-2 py-0.5 rounded font-medium ${tone}`}>
                  {m.supportedNodes.length}/{total}
                </span>
              </td>
              <td className="px-4 py-2.5 font-mono text-xs text-gray-700 break-words max-w-md">
                {m.unsupportedNodes.length > 0 ? m.unsupportedNodes.join(', ') : '-'}
              </td>
              <td
                className="px-4 py-2.5 text-right font-mono text-xs text-gray-700"
                title={
                  m.vmNames.length > 0
                    ? m.vmNames.join('\n') + (more > 0 ? `\n+${more} more` : '')
                    : undefined
                }
              >
                {m.vms}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
};

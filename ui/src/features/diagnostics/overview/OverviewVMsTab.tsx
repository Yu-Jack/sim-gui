import React from 'react';
import type { AbnormalVM } from '../../../api';
import type { VMSelection } from '../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface OverviewVMsTabProps {
  vms: AbnormalVM[];
  onOpenVM?: (selection: VMSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const OverviewVMsTab: React.FC<OverviewVMsTabProps> = ({
  vms,
  onOpenVM,
  onViewResourceYaml,
}) => {
  if (vms.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        All VirtualMachines are Running, or Stopped as their runStrategy expects.
      </div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Namespace</th>
          <th className="px-4 py-2.5 text-left">VM</th>
          <th className="px-4 py-2.5 text-left">Status</th>
          <th className="px-4 py-2.5 text-left">RunStrategy</th>
          <th className="px-4 py-2.5 text-left">Not Ready Since</th>
          <th className="px-4 py-2.5 text-left">Reason</th>
          {onOpenVM && <th className="px-4 py-2.5 text-left">Actions</th>}
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {vms.map((vm) => (
          <tr key={`${vm.namespace}/${vm.name}`}>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">{vm.namespace}</td>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{
                  resourceType: 'virtualmachine.kubevirt.io',
                  namespace: vm.namespace,
                  name: vm.name,
                  label: `VM ${vm.namespace}/${vm.name}`,
                }}
                onOpen={onViewResourceYaml}
              />
            </td>
            <td className="px-4 py-2.5 text-xs">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  vm.shouldBeRunning ? 'bg-red-100 text-red-800' : 'bg-yellow-100 text-yellow-800'
                }`}
                title={vm.shouldBeRunning ? 'Stopped, but runStrategy expects it to run' : undefined}
              >
                {vm.printableStatus}
                {vm.shouldBeRunning && ' (should run)'}
              </span>
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{vm.runStrategy || '-'}</td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-500 whitespace-nowrap">
              {vm.notReadySince || '-'}
            </td>
            <td className="px-4 py-2.5 text-xs text-gray-700">{vm.reason || '-'}</td>
            {onOpenVM && (
              <td className="px-4 py-2.5">
                <button
                  type="button"
                  onClick={() => onOpenVM({ namespace: vm.namespace, vmName: vm.name })}
                  className="text-xs font-medium text-indigo-700 hover:underline"
                >
                  Inspect VM →
                </button>
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
};

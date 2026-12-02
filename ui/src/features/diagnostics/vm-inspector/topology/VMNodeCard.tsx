import React from 'react';
import { Monitor } from 'lucide-react';
import type { VMSummaryInfo, KubeVirtConfigInfo } from '../../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../../components/ResourceYamlDrawer';

interface VMNodeCardProps {
  vm: VMSummaryInfo;
  kubeVirtConfig?: KubeVirtConfigInfo;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const VMNodeCard: React.FC<VMNodeCardProps> = ({
  vm,
  kubeVirtConfig,
  onViewResourceYaml,
}) => (
  <div className="w-full max-w-2xl bg-white rounded-xl border-2 border-indigo-200 shadow-sm p-4">
    <div className="flex items-center justify-between flex-wrap gap-2">
      <div className="flex items-center gap-2.5">
        <div className="p-2 rounded-lg bg-indigo-50 text-indigo-600">
          <Monitor className="h-5 w-5" />
        </div>
        <div>
          <div className="text-[11px] uppercase tracking-wider text-indigo-600 font-semibold">
            VirtualMachine
          </div>
          <div className="font-mono text-sm font-semibold text-gray-900">
            <ResourceYamlLink
              target={{
                resourceType: 'virtualmachine.kubevirt.io',
                namespace: vm.namespace,
                name: vm.name,
                label: `VM ${vm.namespace}/${vm.name}`,
              }}
              onOpen={onViewResourceYaml}
              className="text-sm font-semibold text-gray-900"
            >
              {vm.namespace}/{vm.name}
            </ResourceYamlLink>
          </div>
        </div>
      </div>
      <div className="flex items-center gap-1.5 flex-wrap text-xs">
        <span
          className={`px-2 py-0.5 rounded-full font-medium ${
            vm.printableStatus === 'Running'
              ? 'bg-green-100 text-green-800'
              : vm.printableStatus === 'Stopped'
              ? 'bg-gray-100 text-gray-700'
              : 'bg-yellow-100 text-yellow-800'
          }`}
        >
          {vm.printableStatus}
        </span>
        {(vm.cpuCores || vm.memory) && (
          <span className="px-2 py-0.5 rounded bg-gray-100 text-gray-700 font-mono">
            {vm.cpuCores || '-'} vCPU · {vm.memory || '-'}
          </span>
        )}
        {vm.evictionStrategy && (
          <span className="px-2 py-0.5 rounded bg-indigo-50 text-indigo-700 font-mono">
            {vm.evictionStrategy}
          </span>
        )}
        {kubeVirtConfig?.cpuModel && (
          <span className="px-2 py-0.5 rounded bg-purple-50 text-purple-700 font-mono">
            cpuModel: {kubeVirtConfig.cpuModel}
          </span>
        )}
      </div>
    </div>
  </div>
);

import React from 'react';
import { ArrowDown } from 'lucide-react';
import type { VMInspectorData } from '../../../../api';
import type { LogScanSelection } from '../../../../types';
import type { ResourceYamlTarget } from '../../../../components/ResourceYamlDrawer';
import { VMNodeCard } from './VMNodeCard';
import { RuntimeTopologySection } from './RuntimeTopologySection';
import { StorageTopologySection } from './StorageTopologySection';
import { NetworkTopologySection } from './NetworkTopologySection';
import { DeviceTopologySection } from './DeviceTopologySection';

interface VMTopologyProps {
  data: VMInspectorData;
  onOpenMigration?: () => void;
  onOpenStorage?: (volumeName?: string) => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onOpenDrain?: (node?: string) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const VMTopology: React.FC<VMTopologyProps> = ({
  data,
  onOpenMigration,
  onOpenStorage,
  onOpenLogs,
  onOpenDrain,
  onViewResourceYaml,
}) => {
  const volumes = data.volumes ?? [];
  const pods = data.pods ?? [];
  const migrations = data.migrations ?? [];
  const networks = data.networks ?? [];
  const hostDevices = data.hostDevices ?? [];

  return (
    <div className="p-5 bg-slate-50/70 space-y-5">
      {/* Layer 1: VirtualMachine -> Layer 2: Runtime (VMI/Node, Pods, Migrations) */}
      <div className="flex flex-col items-center">
        <VMNodeCard
          vm={data.vm}
          kubeVirtConfig={data.kubeVirtConfig}
          onViewResourceYaml={onViewResourceYaml}
        />

        <ArrowDown className="h-5 w-5 text-indigo-300 my-1" />

        <RuntimeTopologySection
          vmNamespace={data.vm.namespace}
          vmName={data.vm.name}
          vmi={data.vmi}
          pods={pods}
          migrations={migrations}
          onOpenMigration={onOpenMigration}
          onOpenLogs={onOpenLogs}
          onOpenDrain={onOpenDrain}
          onViewResourceYaml={onViewResourceYaml}
        />
      </div>

      {/* Layer 3: Storage Topology Chain */}
      <StorageTopologySection
        vmNamespace={data.vm.namespace}
        volumes={volumes}
        onOpenStorage={onOpenStorage}
        onOpenLogs={onOpenLogs}
        onViewResourceYaml={onViewResourceYaml}
      />

      {/* Layer 4: Network Topology */}
      <NetworkTopologySection
        vmNamespace={data.vm.namespace}
        networks={networks}
        onViewResourceYaml={onViewResourceYaml}
      />

      {/* Layer 5: Host Devices / SR-IOV / vGPU / PCI / USB Topology */}
      <DeviceTopologySection
        hostDevices={hostDevices}
        onViewResourceYaml={onViewResourceYaml}
      />
    </div>
  );
};

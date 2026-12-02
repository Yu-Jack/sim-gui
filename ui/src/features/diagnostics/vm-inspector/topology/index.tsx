import React from 'react';
import { Monitor, Server, Box, ArrowDown, GitBranch } from 'lucide-react';
import type { VMInspectorData } from '../../../../api';
import type { LogScanSelection } from '../../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../../components/ResourceYamlDrawer';
import { StorageTopologySection } from './StorageTopologySection';
import { NetworkTopologySection } from './NetworkTopologySection';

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

  return (
    <div className="p-5 bg-slate-50/70 space-y-5">
      {/* Layer 1: VirtualMachine */}
      <div className="flex flex-col items-center">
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
                      namespace: data.vm.namespace,
                      name: data.vm.name,
                      label: `VM ${data.vm.namespace}/${data.vm.name}`,
                    }}
                    onOpen={onViewResourceYaml}
                    className="text-sm font-semibold text-gray-900"
                  >
                    {data.vm.namespace}/{data.vm.name}
                  </ResourceYamlLink>
                </div>
              </div>
            </div>
            <div className="flex items-center gap-1.5 flex-wrap text-xs">
              <span
                className={`px-2 py-0.5 rounded-full font-medium ${
                  data.vm.printableStatus === 'Running'
                    ? 'bg-green-100 text-green-800'
                    : data.vm.printableStatus === 'Stopped'
                    ? 'bg-gray-100 text-gray-700'
                    : 'bg-yellow-100 text-yellow-800'
                }`}
              >
                {data.vm.printableStatus}
              </span>
              {(data.vm.cpuCores || data.vm.memory) && (
                <span className="px-2 py-0.5 rounded bg-gray-100 text-gray-700 font-mono">
                  {data.vm.cpuCores || '-'} vCPU · {data.vm.memory || '-'}
                </span>
              )}
              {data.vm.evictionStrategy && (
                <span className="px-2 py-0.5 rounded bg-indigo-50 text-indigo-700 font-mono">
                  {data.vm.evictionStrategy}
                </span>
              )}
              {data.kubeVirtConfig?.cpuModel && (
                <span className="px-2 py-0.5 rounded bg-purple-50 text-purple-700 font-mono">
                  cpuModel: {data.kubeVirtConfig.cpuModel}
                </span>
              )}
            </div>
          </div>
        </div>

        <ArrowDown className="h-5 w-5 text-indigo-300 my-1" />

        {/* Layer 2: VMI + Host Node + virt-launcher Pods + Migrations */}
        <div className="w-full max-w-4xl grid grid-cols-1 md:grid-cols-3 gap-3">
          {/* VMI & Node */}
          <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-3.5">
            <div className="flex items-center justify-between gap-2 mb-2">
              <div className="flex items-center gap-2 text-xs font-semibold text-gray-500 uppercase">
                <Server className="h-4 w-4 text-emerald-600" />
                VMI &amp; Host Node
              </div>
              {data.vmi.exists && data.vmi.nodeName && (onOpenDrain || onOpenLogs) && (
                <div className="flex items-center gap-2 shrink-0">
                  {onOpenDrain && (
                    <button
                      type="button"
                      onClick={() => onOpenDrain(data.vmi.nodeName)}
                      className="text-xs font-medium text-indigo-600 hover:text-indigo-800 hover:underline"
                    >
                      Drain →
                    </button>
                  )}
                  {onOpenLogs && (
                    <button
                      type="button"
                      onClick={() => onOpenLogs({ query: data.vm.name, scope: 'nodes', node: data.vmi.nodeName })}
                      className="text-xs font-medium text-indigo-600 hover:text-indigo-800 hover:underline"
                    >
                      Logs →
                    </button>
                  )}
                </div>
              )}
            </div>
            {data.vmi.exists ? (
              <div className="space-y-1.5 text-xs">
                <div className="flex items-center justify-between">
                  <span className="text-gray-500">VMI</span>
                  <ResourceYamlLink
                    target={{
                      resourceType: 'virtualmachineinstance.kubevirt.io',
                      namespace: data.vm.namespace,
                      name: data.vm.name,
                      label: `VMI ${data.vm.namespace}/${data.vm.name}`,
                    }}
                    onOpen={onViewResourceYaml}
                    className="font-medium text-emerald-700"
                  >
                    {data.vmi.phase || 'Running'}
                  </ResourceYamlLink>
                </div>
                <div className="flex items-center justify-between">
                  <span className="text-gray-500">Node</span>
                  {data.vmi.nodeName ? (
                    <ResourceYamlLink
                      target={{ resourceType: 'node', name: data.vmi.nodeName }}
                      onOpen={onViewResourceYaml}
                      className="font-semibold text-gray-900"
                    />
                  ) : (
                    <span className="font-mono font-semibold text-gray-900">-</span>
                  )}
                </div>
                {data.vmi.guestOS && (
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-gray-500 shrink-0">Guest OS</span>
                    <span className="text-gray-700 truncate" title={data.vmi.guestOS}>
                      {data.vmi.guestOS}
                    </span>
                  </div>
                )}
              </div>
            ) : (
              <div className="text-xs text-gray-400 italic">No active VMI (VM stopped)</div>
            )}
          </div>

          {/* virt-launcher Pods */}
          <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-3.5">
            <div className="flex items-center gap-2 text-xs font-semibold text-gray-500 uppercase mb-2">
              <Box className="h-4 w-4 text-sky-600" />
              virt-launcher Pods ({pods.length})
            </div>
            {pods.length === 0 ? (
              <div className="text-xs text-gray-400 italic">No pods</div>
            ) : (
              <div className="space-y-1.5">
                {pods.map((p) => (
                  <div key={p.name} className="p-2 rounded-lg bg-slate-50 border border-slate-200 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <div className="font-mono font-medium text-gray-900 truncate min-w-0" title={p.name}>
                        <ResourceYamlLink
                          target={{ resourceType: 'pod', namespace: data.vm.namespace, name: p.name }}
                          onOpen={onViewResourceYaml}
                          className="max-w-full truncate font-medium text-gray-900"
                        />
                      </div>
                      {onOpenLogs && (
                        <button
                          type="button"
                          onClick={() => onOpenLogs({ query: p.name, scope: 'pods' })}
                          className="text-[11px] font-medium text-indigo-600 hover:text-indigo-800 hover:underline shrink-0"
                        >
                          Logs →
                        </button>
                      )}
                    </div>
                    <div className="flex items-center justify-between text-[11px] text-gray-600 mt-0.5">
                      <span>{p.phase} ({p.readyCount})</span>
                      {p.nodeName ? (
                        <ResourceYamlLink
                          target={{ resourceType: 'node', name: p.nodeName }}
                          onOpen={onViewResourceYaml}
                          className="text-[11px] text-gray-600"
                        />
                      ) : (
                        <span className="font-mono">-</span>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>

          {/* Live Migrations */}
          <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-3.5">
            <div className="flex items-center justify-between gap-2 mb-2">
              <div className="flex items-center gap-2 text-xs font-semibold text-gray-500 uppercase">
                <GitBranch className="h-4 w-4 text-amber-600" />
                Live Migrations ({migrations.length})
              </div>
              {migrations.length > 0 && onOpenMigration && (
                <button
                  type="button"
                  onClick={onOpenMigration}
                  className="text-xs font-medium text-indigo-600 hover:text-indigo-800 hover:underline shrink-0"
                >
                  Check →
                </button>
              )}
            </div>
            {migrations.length === 0 ? (
              <div className="text-xs text-gray-400 italic">No migration records</div>
            ) : (
              <div className="space-y-1.5">
                {migrations.slice(0, 3).map((m) => (
                  <div key={m.name} className="p-2 rounded-lg bg-slate-50 border border-slate-200 text-xs">
                    <div className="flex items-center justify-between gap-1">
                      <div className="font-mono text-[11px] text-gray-800 truncate min-w-0" title={m.name}>
                        <ResourceYamlLink
                          target={{
                            resourceType: 'virtualmachineinstancemigration.kubevirt.io',
                            namespace: data.vm.namespace,
                            name: m.name,
                          }}
                          onOpen={onViewResourceYaml}
                          className="max-w-full truncate text-[11px] text-gray-800"
                        />
                      </div>
                      <span
                        className={`px-1.5 py-0.5 rounded text-[10px] font-medium shrink-0 ${
                          m.failed
                            ? 'bg-red-100 text-red-800'
                            : m.completed
                            ? 'bg-green-100 text-green-800'
                            : 'bg-yellow-100 text-yellow-800'
                        }`}
                      >
                        {m.phase}
                      </span>
                    </div>
                    {(m.sourceNode || m.targetNode) && (
                      <div className="font-mono text-[11px] text-gray-500 mt-0.5">
                        {m.sourceNode || '?'} → {m.targetNode || '?'}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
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
    </div>
  );
};

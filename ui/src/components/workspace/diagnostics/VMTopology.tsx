import React from 'react';
import {
  Monitor,
  Server,
  Box,
  HardDrive,
  Database,
  Disc,
  Layers,
  Network,
  ArrowDown,
  ArrowRight,
  GitBranch,
  Lock,
} from 'lucide-react';
import type { VMInspectorData } from '../../../api/client';
import { ResourceYamlLink, type ResourceYamlTarget } from '../ResourceYamlDrawer';
import type { LogScanSelection } from './LogScanner';

interface VMTopologyProps {
  data: VMInspectorData;
  onOpenMigration?: () => void;
  onOpenStorage?: (volumeName?: string) => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onOpenDrain?: (node?: string) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

const formatBytes = (bytes?: number): string => {
  if (!bytes || bytes <= 0) return '-';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  let idx = 0;
  let val = bytes;
  while (val >= 1024 && idx < units.length - 1) {
    val /= 1024;
    idx++;
  }
  return `${val.toFixed(1)} ${units[idx]}`;
};

const robustnessClass = (rob?: string) => {
  const v = (rob || '').toLowerCase();
  if (v === 'healthy') return 'bg-green-100 text-green-800 border-green-200';
  if (v === 'faulted') return 'bg-red-100 text-red-800 border-red-200';
  if (v === 'degraded') return 'bg-yellow-100 text-yellow-800 border-yellow-200';
  return 'bg-gray-100 text-gray-700 border-gray-200';
};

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
      <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 space-y-3">
        <div className="flex items-center gap-2 text-xs font-semibold text-gray-700 uppercase">
          <HardDrive className="h-4 w-4 text-indigo-600" />
          Storage Topology (Disk → PVC → SC / VMImage → Longhorn Volume → Replicas)
        </div>

        {volumes.length === 0 ? (
          <div className="text-xs text-gray-400 italic">No volumes attached</div>
        ) : (
          <div className="space-y-3">
            {volumes.map((v) => (
              <div
                key={v.diskName}
                className="p-3 rounded-lg bg-slate-50 border border-slate-200 flex flex-wrap items-stretch gap-2"
              >
                {/* Disk Node */}
                <div className="min-w-[140px] bg-white rounded-lg border border-gray-200 p-2.5 text-xs flex flex-col justify-center">
                  <div className="text-[10px] uppercase text-gray-400 font-semibold">Disk ({v.sourceType})</div>
                  <div className="font-mono font-semibold text-gray-900 mt-0.5 break-all">{v.diskName}</div>
                </div>

                {v.pvcName && (
                  <>
                    <div className="flex items-center text-gray-400">
                      <ArrowRight className="h-4 w-4" />
                    </div>

                    {/* PVC + SC + VMImage Node */}
                    <div className="min-w-[220px] flex-1 bg-white rounded-lg border border-gray-200 p-2.5 text-xs space-y-1.5">
                      <div className="flex items-center justify-between gap-2">
                        <span className="text-[10px] uppercase text-gray-400 font-semibold inline-flex items-center gap-1">
                          <Database className="h-3 w-3" /> PVC
                        </span>
                        {v.pvcPhase && (
                          <span
                            className={`px-1.5 py-0.5 rounded text-[10px] font-medium ${
                              v.pvcPhase === 'Bound' ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                            }`}
                          >
                            {v.pvcPhase}
                          </span>
                        )}
                      </div>
                      <div className="font-mono font-medium text-gray-900 break-all">
                        <ResourceYamlLink
                          target={{
                            resourceType: 'pvc',
                            namespace: data.vm.namespace,
                            name: v.pvcName,
                          }}
                          onOpen={v.pvcPhase !== 'Missing' ? onViewResourceYaml : undefined}
                          className="font-medium text-gray-900 break-all"
                        />
                      </div>
                      <div className="text-[11px] text-gray-600 flex flex-wrap gap-1.5">
                        {v.capacity && <span className="font-mono bg-gray-100 px-1.5 py-0.5 rounded">{v.capacity}</span>}
                        {v.storageClass && (
                          <span className="font-mono bg-indigo-50 text-indigo-700 px-1.5 py-0.5 rounded">
                            <ResourceYamlLink
                              target={{ resourceType: 'storageclass', name: v.storageClass }}
                              onOpen={onViewResourceYaml}
                              className="text-indigo-700"
                            >
                              SC: {v.storageClass}
                            </ResourceYamlLink>
                          </span>
                        )}
                        {v.isThirdPartyCSI && (
                          <span className="bg-purple-100 text-purple-800 px-1.5 py-0.5 rounded font-medium">
                            3rd-party CSI
                          </span>
                        )}
                      </div>
                      {v.vmImage && (
                        <div className="mt-1.5 p-2 rounded bg-sky-50 border border-sky-200 text-[11px] space-y-0.5">
                          <div className="font-semibold text-sky-900 inline-flex items-center gap-1">
                            <Disc className="h-3 w-3" />
                            VirtualMachineImage
                          </div>
                          {v.vmImage.name ? (
                            <div className="font-mono text-sky-800 break-all">
                              <ResourceYamlLink
                                target={{
                                  resourceType: 'virtualmachineimages.harvesterhci.io',
                                  namespace: v.vmImage.namespace || data.vm.namespace,
                                  name: v.vmImage.name,
                                }}
                                onOpen={onViewResourceYaml}
                                className="text-sky-800 break-all"
                              >
                                {v.vmImage.namespace}/{v.vmImage.displayName || v.vmImage.name}
                                {typeof v.vmImage.progress === 'number' ? ` (${v.vmImage.progress}%)` : ''}
                              </ResourceYamlLink>
                            </div>
                          ) : null}
                          {v.vmImage.backingImage && (
                            <div className="font-mono text-[10px] text-sky-700 break-all">
                              <ResourceYamlLink
                                target={{
                                  resourceType: 'backingimages.longhorn.io',
                                  namespace: 'longhorn-system',
                                  name: v.vmImage.backingImage,
                                }}
                                onOpen={onViewResourceYaml}
                                className="text-[10px] text-sky-700 break-all"
                              >
                                backingImage: {v.vmImage.backingImage}
                              </ResourceYamlLink>
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  </>
                )}

                {v.longhornVolumeName && (
                  <>
                    <div className="flex items-center text-gray-400">
                      <ArrowRight className="h-4 w-4" />
                    </div>

                    {/* Longhorn Volume Node */}
                    <div className="min-w-[240px] flex-1 bg-white rounded-lg border border-gray-200 p-2.5 text-xs space-y-1.5">
                      <div className="flex items-center justify-between gap-2 flex-wrap">
                        <span className="text-[10px] uppercase text-gray-400 font-semibold">Longhorn Volume</span>
                        <div className="flex items-center gap-2">
                          {onOpenStorage && (
                            <button
                              type="button"
                              onClick={() => onOpenStorage(v.longhornVolumeName)}
                              className="text-[11px] font-medium text-indigo-600 hover:text-indigo-800 hover:underline"
                            >
                              Storage →
                            </button>
                          )}
                          {onOpenLogs && (
                            <button
                              type="button"
                              onClick={() => onOpenLogs({ query: v.longhornVolumeName!, scope: 'pods' })}
                              className="text-[11px] font-medium text-indigo-600 hover:text-indigo-800 hover:underline"
                            >
                              Logs →
                            </button>
                          )}
                          <span className={`px-1.5 py-0.5 rounded border text-[10px] font-medium ${robustnessClass(v.longhornRobustness)}`}>
                            {v.longhornState} / {v.longhornRobustness || 'unknown'}
                          </span>
                        </div>
                      </div>
                      <div className="font-mono font-medium text-gray-900 break-all">
                        <ResourceYamlLink
                          target={{
                            resourceType: 'volumes.longhorn.io',
                            namespace: 'longhorn-system',
                            name: v.longhornVolumeName,
                          }}
                          onOpen={onViewResourceYaml}
                          className="font-medium text-gray-900 break-all"
                        />
                      </div>
                      <div className="flex flex-wrap gap-1 text-[10px]">
                        {v.accessMode && (
                          <span className="px-1.5 py-0.5 rounded bg-gray-100 text-gray-700 font-mono uppercase">
                            {v.accessMode}
                          </span>
                        )}
                        {v.dataEngine && (
                          <span className="px-1.5 py-0.5 rounded bg-gray-100 text-gray-700 font-mono">
                            engine: {v.dataEngine}
                          </span>
                        )}
                        {v.dataLocality && (
                          <span className="px-1.5 py-0.5 rounded bg-gray-100 text-gray-700 font-mono">
                            locality: {v.dataLocality}
                          </span>
                        )}
                        {v.migratable !== undefined && (
                          <span
                            className={`px-1.5 py-0.5 rounded font-mono ${
                              v.migratable ? 'bg-green-50 text-green-700' : 'bg-amber-50 text-amber-800'
                            }`}
                          >
                            migratable: {String(v.migratable)}
                          </span>
                        )}
                        {v.actualSize ? (
                          <span className="px-1.5 py-0.5 rounded bg-gray-100 text-gray-700 font-mono">
                            actual: {formatBytes(v.actualSize)}
                          </span>
                        ) : null}
                        {v.encrypted && (
                          <span className="px-1.5 py-0.5 rounded bg-indigo-50 text-indigo-700 inline-flex items-center gap-0.5">
                            <Lock className="h-2.5 w-2.5" /> encrypted
                          </span>
                        )}
                      </div>

                      {/* Replicas */}
                      {v.replicas && v.replicas.length > 0 && (
                        <div className="pt-1.5 border-t border-gray-100">
                          <div className="text-[10px] text-gray-400 font-semibold uppercase mb-1 inline-flex items-center gap-1">
                            <Layers className="h-3 w-3" />
                            Replicas ({v.replicas.length}/{v.numberOfReplicas || v.replicas.length})
                          </div>
                          <div className="space-y-1">
                            {v.replicas.map((r) => {
                              const healthy = r.currentState.toLowerCase() === 'running' && !r.failedAt;
                              return (
                                <div
                                  key={r.name}
                                  title={`${r.name}${r.instanceManagerName ? ` (IM: ${r.instanceManagerName})` : ''}`}
                                  className={`px-2 py-1 rounded text-[11px] font-mono border ${
                                    healthy
                                      ? 'bg-emerald-50 text-emerald-900 border-emerald-200'
                                      : 'bg-red-50 text-red-900 border-red-200'
                                  }`}
                                >
                                  <div className="flex items-center justify-between gap-2">
                                    <ResourceYamlLink
                                      target={{
                                        resourceType: 'replicas.longhorn.io',
                                        namespace: 'longhorn-system',
                                        name: r.name,
                                      }}
                                      onOpen={onViewResourceYaml}
                                      className="font-semibold"
                                    >
                                      {r.nodeID || '?'}
                                    </ResourceYamlLink>
                                    <span className="text-[10px]">{r.currentState}</span>
                                  </div>
                                  {r.dataPath && (
                                    <div className="text-[10px] opacity-80 break-all mt-0.5 select-all">
                                      {r.dataPath}
                                    </div>
                                  )}
                                </div>
                              );
                            })}
                          </div>
                        </div>
                      )}
                    </div>
                  </>
                )}
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Layer 4: Network Topology */}
      <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-4 space-y-3">
        <div className="flex items-center gap-2 text-xs font-semibold text-gray-700 uppercase">
          <Network className="h-4 w-4 text-teal-600" />
          Network Topology (NIC → Multus NAD → Bridge / VLAN → Guest IP)
        </div>
        {networks.length === 0 ? (
          <div className="text-xs text-gray-400 italic">No networks configured</div>
        ) : (
          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            {networks.map((n) => (
              <div
                key={n.name}
                className="p-3 rounded-lg bg-slate-50 border border-slate-200 flex items-center gap-2 flex-wrap text-xs"
              >
                <div className="bg-white rounded border border-gray-200 px-2.5 py-1.5">
                  <div className="text-[10px] text-gray-400 uppercase">{n.type}</div>
                  <div className="font-mono font-semibold text-gray-900">{n.name}</div>
                </div>
                {n.multusNetworkName && (
                  <>
                    <ArrowRight className="h-3.5 w-3.5 text-gray-400 shrink-0" />
                    <div className="bg-white rounded border border-gray-200 px-2.5 py-1.5">
                      <div className="text-[10px] text-gray-400 uppercase">Multus NAD</div>
                      {(() => {
                        const parts = n.multusNetworkName.split('/');
                        const nadNs = parts.length === 2 ? parts[0] : data.vm.namespace;
                        const nadName = parts.length === 2 ? parts[1] : n.multusNetworkName;
                        const canViewNad =
                          n.nadStatus !== 'missing' &&
                          n.nadStatus !== 'not_collected' &&
                          n.nadExists !== false;
                        return (
                          <div
                            className={`font-mono font-medium ${
                              n.nadStatus === 'not_collected'
                                ? 'text-blue-700'
                                : n.nadStatus === 'missing' || n.nadExists === false
                                ? 'text-red-700'
                                : 'text-gray-900'
                            }`}
                          >
                            <ResourceYamlLink
                              target={{
                                resourceType: 'network-attachment-definitions.k8s.cni.cncf.io',
                                namespace: nadNs,
                                name: nadName,
                              }}
                              onOpen={canViewNad ? onViewResourceYaml : undefined}
                              className="font-medium"
                            >
                              {n.multusNetworkName}
                            </ResourceYamlLink>
                            {n.nadStatus === 'not_collected' ? ' (not collected)' : ''}
                            {n.nadStatus === 'missing' ? ' (missing)' : ''}
                          </div>
                        );
                      })()}
                      {(n.bridge || n.vlanID !== undefined) && (
                        <div className="text-[11px] text-gray-500 font-mono">
                          {n.bridge || '-'}{n.vlanID !== undefined && n.vlanID !== null ? ` · VLAN ${n.vlanID}` : ''}
                        </div>
                      )}
                    </div>
                  </>
                )}
                {(n.ipAddress || n.mac) && (
                  <>
                    <ArrowRight className="h-3.5 w-3.5 text-gray-400 shrink-0" />
                    <div className="bg-white rounded border border-gray-200 px-2.5 py-1.5 font-mono">
                      <div className="text-gray-900 font-medium">{n.ipAddress || '-'}</div>
                      {n.mac && <div className="text-[10px] text-gray-500">{n.mac}</div>}
                    </div>
                  </>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
};

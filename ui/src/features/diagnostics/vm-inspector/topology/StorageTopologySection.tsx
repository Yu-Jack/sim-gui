import React from 'react';
import { HardDrive, Database, Disc, Layers, ArrowRight, Lock } from 'lucide-react';
import type { VMVolumeChain } from '../../../../api';
import type { LogScanSelection } from '../../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../../components/ResourceYamlDrawer';
import { formatBytes } from '../../../../utils/format';

interface StorageTopologySectionProps {
  vmNamespace: string;
  volumes: VMVolumeChain[];
  onOpenStorage?: (volumeName?: string) => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

const robustnessClass = (rob?: string) => {
  const v = (rob || '').toLowerCase();
  if (v === 'healthy') return 'bg-green-100 text-green-800 border-green-200';
  if (v === 'faulted') return 'bg-red-100 text-red-800 border-red-200';
  if (v === 'degraded') return 'bg-yellow-100 text-yellow-800 border-yellow-200';
  return 'bg-gray-100 text-gray-700 border-gray-200';
};

export const StorageTopologySection: React.FC<StorageTopologySectionProps> = ({
  vmNamespace,
  volumes,
  onOpenStorage,
  onOpenLogs,
  onViewResourceYaml,
}) => (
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
                        namespace: vmNamespace,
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
                              namespace: v.vmImage.namespace || vmNamespace,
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
);

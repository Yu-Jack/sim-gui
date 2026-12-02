import React from 'react';
import type { VMVolumeChain } from '../../../api';
import type { LogScanSelection } from '../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { getRobustnessBadgeClass } from './helpers';

interface VMStorageTabProps {
  vmNamespace: string;
  volumes: VMVolumeChain[];
  onOpenStorage?: (volumeName?: string) => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const VMStorageTab: React.FC<VMStorageTabProps> = ({
  vmNamespace,
  volumes,
  onOpenStorage,
  onOpenLogs,
  onViewResourceYaml,
}) => {
  if (volumes.length === 0) {
    return <div className="p-6 text-center text-sm text-gray-500">No volumes defined on this VM.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Disk</th>
          <th className="px-4 py-2.5 text-left">Source</th>
          <th className="px-4 py-2.5 text-left">PVC / Phase</th>
          <th className="px-4 py-2.5 text-left">SC / VMImage</th>
          <th className="px-4 py-2.5 text-left">Longhorn Volume</th>
          <th className="px-4 py-2.5 text-left">State / Details</th>
          <th className="px-4 py-2.5 text-left">Node / Replicas</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {volumes.map((v) => (
          <tr key={v.diskName}>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">{v.diskName}</td>
            <td className="px-4 py-2.5 text-xs text-gray-600">{v.sourceType}</td>
            <td className="px-4 py-2.5 text-xs">
              {v.pvcName ? (
                <div className="flex items-center gap-1.5 flex-wrap">
                  <ResourceYamlLink
                    target={{
                      resourceType: 'pvc',
                      namespace: vmNamespace,
                      name: v.pvcName,
                    }}
                    onOpen={v.pvcPhase !== 'Missing' ? onViewResourceYaml : undefined}
                    className="text-gray-900"
                  />
                  {v.capacity && <span className="text-gray-500 font-mono">({v.capacity})</span>}
                  {v.pvcPhase && (
                    <span
                      className={`px-1.5 py-0.5 rounded text-[11px] font-medium ${
                        v.pvcPhase === 'Bound' ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
                      }`}
                    >
                      {v.pvcPhase}
                    </span>
                  )}
                </div>
              ) : (
                '-'
              )}
            </td>
            <td className="px-4 py-2.5 text-xs text-gray-600">
              <div>
                {v.storageClass ? (
                  <ResourceYamlLink
                    target={{ resourceType: 'storageclass', name: v.storageClass }}
                    onOpen={onViewResourceYaml}
                  />
                ) : (
                  '-'
                )}
              </div>
              {v.vmImage && (
                <div className="text-[11px] text-sky-700 mt-0.5 font-mono">
                  {v.vmImage.name ? (
                    <ResourceYamlLink
                      target={{
                        resourceType: 'virtualmachineimages.harvesterhci.io',
                        namespace: v.vmImage.namespace,
                        name: v.vmImage.name,
                        label: `VMImage ${v.vmImage.namespace}/${v.vmImage.name}`,
                      }}
                      onOpen={onViewResourceYaml}
                      className="text-sky-700"
                    >
                      VMImage: {v.vmImage.namespace}/{v.vmImage.displayName || v.vmImage.name}
                    </ResourceYamlLink>
                  ) : v.vmImage.backingImage ? (
                    <ResourceYamlLink
                      target={{
                        resourceType: 'backingimages.longhorn.io',
                        namespace: 'longhorn-system',
                        name: v.vmImage.backingImage,
                      }}
                      onOpen={onViewResourceYaml}
                      className="text-sky-700"
                    >
                      backingImage: {v.vmImage.backingImage}
                    </ResourceYamlLink>
                  ) : (
                    ''
                  )}
                </div>
              )}
              {v.isThirdPartyCSI && (
                <span className="inline-block mt-0.5 px-1.5 py-0.5 rounded bg-purple-100 text-purple-800 text-[10px] font-medium">
                  3rd-party CSI
                </span>
              )}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">
              <div>
                {v.longhornVolumeName ? (
                  <ResourceYamlLink
                    target={{
                      resourceType: 'volumes.longhorn.io',
                      namespace: 'longhorn-system',
                      name: v.longhornVolumeName,
                    }}
                    onOpen={onViewResourceYaml}
                  />
                ) : (
                  '-'
                )}
              </div>
              {v.longhornVolumeName && (onOpenStorage || onOpenLogs) && (
                <div className="flex items-center gap-2 mt-1 font-sans">
                  {onOpenStorage && (
                    <button
                      type="button"
                      onClick={() => onOpenStorage(v.longhornVolumeName)}
                      className="text-[11px] font-medium text-indigo-700 hover:underline"
                    >
                      Storage →
                    </button>
                  )}
                  {onOpenLogs && (
                    <button
                      type="button"
                      onClick={() => onOpenLogs({ query: v.longhornVolumeName!, scope: 'pods' })}
                      className="text-[11px] font-medium text-indigo-700 hover:underline"
                    >
                      Logs →
                    </button>
                  )}
                </div>
              )}
            </td>
            <td className="px-4 py-2.5 text-xs space-y-1">
              <div>
                {v.longhornRobustness ? (
                  <span
                    className={`px-2 py-0.5 rounded font-medium ${getRobustnessBadgeClass(v.longhornRobustness)}`}
                  >
                    {v.longhornState} / {v.longhornRobustness}
                  </span>
                ) : (
                  v.longhornState || '-'
                )}
              </div>
              {(v.accessMode || v.dataEngine || v.dataLocality || v.migratable !== undefined) && (
                <div className="flex flex-wrap gap-1 text-[10px] font-mono text-gray-600">
                  {v.accessMode && <span className="px-1 bg-gray-100 rounded uppercase">{v.accessMode}</span>}
                  {v.dataEngine && <span className="px-1 bg-gray-100 rounded">{v.dataEngine}</span>}
                  {v.dataLocality && <span className="px-1 bg-gray-100 rounded">{v.dataLocality}</span>}
                  {v.migratable !== undefined && (
                    <span className="px-1 bg-gray-100 rounded">mig:{String(v.migratable)}</span>
                  )}
                </div>
              )}
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
              <div>{v.currentNodeID || '-'}</div>
              {v.replicas && v.replicas.length > 0 && (
                <div className="space-y-1 mt-1">
                  {v.replicas.map((r) => (
                    <div
                      key={r.name}
                      className={`px-1.5 py-0.5 rounded text-[10px] ${
                        r.currentState.toLowerCase() === 'running' && !r.failedAt
                          ? 'bg-emerald-50 text-emerald-800'
                          : 'bg-red-50 text-red-800'
                      }`}
                    >
                      <ResourceYamlLink
                        target={{
                          resourceType: 'replicas.longhorn.io',
                          namespace: 'longhorn-system',
                          name: r.name,
                        }}
                        onOpen={onViewResourceYaml}
                        className="text-[10px]"
                      >
                        <span className="font-semibold">{r.nodeID || '?'}</span> ({r.currentState})
                      </ResourceYamlLink>
                      {r.dataPath && (
                        <div className="text-[10px] opacity-80 break-all select-all">{r.dataPath}</div>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

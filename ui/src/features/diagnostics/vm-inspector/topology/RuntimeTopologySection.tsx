import React from 'react';
import { Server, Box, GitBranch } from 'lucide-react';
import type { VMISummaryInfo, VMPodInfo, VMMigrationInfo } from '../../../../api';
import type { LogScanSelection } from '../../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../../components/ResourceYamlDrawer';

interface RuntimeTopologySectionProps {
  vmNamespace: string;
  vmName: string;
  vmi: VMISummaryInfo;
  pods: VMPodInfo[];
  migrations: VMMigrationInfo[];
  onOpenMigration?: () => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onOpenDrain?: (node?: string) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const RuntimeTopologySection: React.FC<RuntimeTopologySectionProps> = ({
  vmNamespace,
  vmName,
  vmi,
  pods,
  migrations,
  onOpenMigration,
  onOpenLogs,
  onOpenDrain,
  onViewResourceYaml,
}) => (
  <div className="w-full max-w-4xl grid grid-cols-1 md:grid-cols-3 gap-3">
    {/* VMI & Node */}
    <div className="bg-white rounded-xl border border-gray-200 shadow-sm p-3.5">
      <div className="flex items-center justify-between gap-2 mb-2">
        <div className="flex items-center gap-2 text-xs font-semibold text-gray-500 uppercase">
          <Server className="h-4 w-4 text-emerald-600" />
          VMI &amp; Host Node
        </div>
        {vmi.exists && vmi.nodeName && (onOpenDrain || onOpenLogs) && (
          <div className="flex items-center gap-2 shrink-0">
            {onOpenDrain && (
              <button
                type="button"
                onClick={() => onOpenDrain(vmi.nodeName)}
                className="text-xs font-medium text-indigo-600 hover:text-indigo-800 hover:underline"
              >
                Drain →
              </button>
            )}
            {onOpenLogs && (
              <button
                type="button"
                onClick={() => onOpenLogs({ query: vmName, scope: 'nodes', node: vmi.nodeName })}
                className="text-xs font-medium text-indigo-600 hover:text-indigo-800 hover:underline"
              >
                Logs →
              </button>
            )}
          </div>
        )}
      </div>
      {vmi.exists ? (
        <div className="space-y-1.5 text-xs">
          <div className="flex items-center justify-between">
            <span className="text-gray-500">VMI</span>
            <ResourceYamlLink
              target={{
                resourceType: 'virtualmachineinstance.kubevirt.io',
                namespace: vmNamespace,
                name: vmName,
                label: `VMI ${vmNamespace}/${vmName}`,
              }}
              onOpen={onViewResourceYaml}
              className="font-medium text-emerald-700"
            >
              {vmi.phase || 'Running'}
            </ResourceYamlLink>
          </div>
          <div className="flex items-start justify-between gap-2">
            <span className="text-gray-500 shrink-0">Node</span>
            {vmi.nodeName ? (
              <ResourceYamlLink
                target={{ resourceType: 'node', name: vmi.nodeName }}
                onOpen={onViewResourceYaml}
                className="font-semibold text-gray-900 break-all"
              />
            ) : (
              <span className="font-mono font-semibold text-gray-900">-</span>
            )}
          </div>
          {vmi.guestOS && (
            <div className="flex items-center justify-between gap-2">
              <span className="text-gray-500 shrink-0">Guest OS</span>
              <span className="text-gray-700 truncate" title={vmi.guestOS}>
                {vmi.guestOS}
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
              <div className="flex items-start justify-between gap-2">
                <div className="font-mono font-medium text-gray-900 min-w-0 flex-1">
                  <ResourceYamlLink
                    target={{ resourceType: 'pod', namespace: vmNamespace, name: p.name }}
                    onOpen={onViewResourceYaml}
                    className="font-medium text-gray-900 break-all"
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
              <div className="flex items-start justify-between gap-2 text-[11px] text-gray-600 mt-0.5">
                <span className="shrink-0">
                  {p.phase} ({p.readyCount})
                </span>
                {p.nodeName ? (
                  <ResourceYamlLink
                    target={{ resourceType: 'node', name: p.nodeName }}
                    onOpen={onViewResourceYaml}
                    className="text-[11px] text-gray-600 break-all"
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
              <div className="flex items-start justify-between gap-2">
                <div className="font-mono text-[11px] text-gray-800 min-w-0 flex-1">
                  <ResourceYamlLink
                    target={{
                      resourceType: 'virtualmachineinstancemigration.kubevirt.io',
                      namespace: vmNamespace,
                      name: m.name,
                    }}
                    onOpen={onViewResourceYaml}
                    className="text-[11px] text-gray-800 break-all"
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
                <div className="font-mono text-[11px] text-gray-500 mt-0.5 break-all">
                  {m.sourceNode || '?'} → {m.targetNode || '?'}
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  </div>
);

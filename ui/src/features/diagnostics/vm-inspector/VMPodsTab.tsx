import React from 'react';
import type { VMPodInfo, VMMigrationInfo, VMPodScheduling } from '../../../api';
import type { LogScanSelection, VMSelection } from '../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';
import { SchedulingNodeTable } from '../../../components/SchedulingNodeTable';

interface VMPodsTabProps {
  vmNamespace: string;
  vmName: string;
  pods: VMPodInfo[];
  migrations: VMMigrationInfo[];
  scheduling?: VMPodScheduling[];
  onOpenMigration?: (selection: VMSelection) => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const VMPodsTab: React.FC<VMPodsTabProps> = ({
  vmNamespace,
  vmName,
  pods,
  migrations,
  scheduling,
  onOpenMigration,
  onOpenLogs,
  onViewResourceYaml,
}) => (
  <div className="divide-y divide-gray-200">
    <div>
      <div className="px-4 py-2 bg-gray-50 text-xs font-semibold text-gray-700">virt-launcher Pods</div>
      {pods.length === 0 ? (
        <div className="p-4 text-sm text-gray-500">No pods found for this VM.</div>
      ) : (
        <table className="min-w-full divide-y divide-gray-100 text-sm">
          <thead className="bg-gray-50/50 text-xs uppercase text-gray-500">
            <tr>
              <th className="px-4 py-2 text-left">Pod</th>
              <th className="px-4 py-2 text-left">Phase</th>
              <th className="px-4 py-2 text-left">Ready</th>
              <th className="px-4 py-2 text-right">Restarts</th>
              <th className="px-4 py-2 text-left">Node</th>
              <th className="px-4 py-2 text-left">Pod IP</th>
              {onOpenLogs && <th className="px-4 py-2 text-left">Actions</th>}
            </tr>
          </thead>
          <tbody className="divide-y divide-gray-100">
            {pods.map((p) => (
              <tr key={p.name}>
                <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">
                  <ResourceYamlLink
                    target={{ resourceType: 'pod', namespace: vmNamespace, name: p.name }}
                    onOpen={onViewResourceYaml}
                  />
                </td>
                <td className="px-4 py-2 text-xs">{p.phase}{p.reason ? ` (${p.reason})` : ''}</td>
                <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.readyCount}</td>
                <td className="px-4 py-2 text-right font-mono text-xs">{p.restarts}</td>
                <td className="px-4 py-2 font-mono text-xs text-gray-600">
                  {p.nodeName ? (
                    <ResourceYamlLink
                      target={{ resourceType: 'node', name: p.nodeName }}
                      onOpen={onViewResourceYaml}
                    />
                  ) : (
                    '-'
                  )}
                </td>
                <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.podIP || '-'}</td>
                {onOpenLogs && (
                  <td className="px-4 py-2">
                    <button
                      type="button"
                      onClick={() => onOpenLogs({ query: p.name, scope: 'pods' })}
                      className="text-xs font-medium text-indigo-700 hover:underline"
                    >
                      Logs →
                    </button>
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>

    {scheduling?.map((s) => (
      <div key={s.podName}>
        <div className="px-4 py-2 bg-gray-50 text-xs font-semibold text-gray-700">
          Scheduling Analysis: <span className="font-mono">{s.podName}</span>
          <span className="ml-2 font-normal text-gray-500">
            (nodeSelector, required node affinity, taints, cordon; resources and volumes are not evaluated)
          </span>
        </div>
        <div className="p-4">
          <SchedulingNodeTable nodes={s.nodes} blockingOnAllNodes={s.blockingOnAllNodes} />
        </div>
      </div>
    ))}

    <div>
      <div className="px-4 py-2 bg-gray-50 flex items-center justify-between gap-2">
        <span className="text-xs font-semibold text-gray-700">Live Migrations (VMIM)</span>
        {migrations.length > 0 && onOpenMigration && (
          <button
            type="button"
            onClick={() => onOpenMigration({ namespace: vmNamespace, vmName })}
            className="inline-flex items-center text-xs font-medium text-indigo-700 hover:underline"
          >
            Check Live Migration →
          </button>
        )}
      </div>
      {migrations.length === 0 ? (
        <div className="p-4 text-sm text-gray-500">No migration history found for this VM.</div>
      ) : (
        <table className="min-w-full divide-y divide-gray-100 text-sm">
          <thead className="bg-gray-50/50 text-xs uppercase text-gray-500">
            <tr>
              <th className="px-4 py-2 text-left">Migration</th>
              <th className="px-4 py-2 text-left">Phase</th>
              <th className="px-4 py-2 text-left">Source → Target</th>
              <th className="px-4 py-2 text-left">Failure Reason</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-gray-100">
            {migrations.map((m) => (
              <tr key={m.name}>
                <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">
                  <ResourceYamlLink
                    target={{
                      resourceType: 'virtualmachineinstancemigration.kubevirt.io',
                      namespace: vmNamespace,
                      name: m.name,
                      label: `VMIM ${vmNamespace}/${m.name}`,
                    }}
                    onOpen={onViewResourceYaml}
                  />
                </td>
                <td className="px-4 py-2 text-xs">
                  <span
                    className={`px-2 py-0.5 rounded font-medium ${
                      m.failed
                        ? 'bg-red-100 text-red-800'
                        : m.completed
                        ? 'bg-green-100 text-green-800'
                        : 'bg-blue-100 text-blue-800'
                    }`}
                  >
                    {m.phase || (m.failed ? 'Failed' : m.completed ? 'Succeeded' : 'Running')}
                  </span>
                </td>
                <td className="px-4 py-2 font-mono text-xs text-gray-600">
                  {m.sourceNode || '-'} → {m.targetNode || '-'}
                </td>
                <td className="px-4 py-2 text-xs text-red-700">{m.failureReason || '-'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </div>
  </div>
);

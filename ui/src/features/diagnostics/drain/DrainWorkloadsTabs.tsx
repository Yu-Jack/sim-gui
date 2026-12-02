import React from 'react';
import type { StuckMigrationInfo, DrainBlockingPod, DrainNodeStatus } from '../../../api';
import type { VMSelection } from '../../../types';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface DrainMigrationsTabProps {
  migrations: StuckMigrationInfo[];
  onOpenVM: (selection: VMSelection) => void;
  onOpenMigration: (selection: VMSelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const DrainMigrationsTab: React.FC<DrainMigrationsTabProps> = ({
  migrations,
  onOpenVM,
  onOpenMigration,
  onViewResourceYaml,
}) => {
  if (migrations.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        No active/in-progress VM migrations.
      </div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Migration</th>
          <th className="px-4 py-2.5 text-left">VM</th>
          <th className="px-4 py-2.5 text-left">Phase</th>
          <th className="px-4 py-2.5 text-left">Source → Target</th>
          <th className="px-4 py-2.5 text-left">Actions</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {migrations.map((m) => (
          <tr key={`${m.namespace}/${m.name}`}>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{
                  resourceType: 'virtualmachineinstancemigration.kubevirt.io',
                  namespace: m.namespace,
                  name: m.name,
                  label: `VMIM ${m.namespace}/${m.name}`,
                }}
                onOpen={onViewResourceYaml}
              >
                {m.namespace}/{m.name}
              </ResourceYamlLink>
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{m.vmiName}</td>
            <td className="px-4 py-2.5 text-xs">
              <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800 font-medium">
                {m.phase}
              </span>
            </td>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-600">
              {m.sourceNode || '-'} → {m.targetNode || '-'}
            </td>
            <td className="px-4 py-2.5">
              {m.vmiName ? (
                <span className="inline-flex flex-wrap gap-2">
                  <button
                    type="button"
                    onClick={() => onOpenVM({ namespace: m.namespace, vmName: m.vmiName })}
                    className="text-xs font-medium text-indigo-700 hover:underline"
                  >
                    Inspect VM
                  </button>
                  <button
                    type="button"
                    onClick={() => onOpenMigration({ namespace: m.namespace, vmName: m.vmiName })}
                    className="text-xs font-medium text-indigo-700 hover:underline"
                  >
                    Check Live Migration
                  </button>
                </span>
              ) : null}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

interface DrainPodsTabProps {
  pods: DrainBlockingPod[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const DrainPodsTab: React.FC<DrainPodsTabProps> = ({ pods, onViewResourceYaml }) => {
  if (pods.length === 0) {
    return (
      <div className="p-6 text-center text-sm text-gray-500">
        No un-evicted non-DaemonSet pods on draining/cordoned nodes.
      </div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2.5 text-left">Node</th>
          <th className="px-4 py-2.5 text-left">Namespace / Pod</th>
          <th className="px-4 py-2.5 text-left">Owner</th>
          <th className="px-4 py-2.5 text-left">Phase</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {pods.map((p) => (
          <tr key={`${p.namespace}/${p.name}`}>
            <td className="px-4 py-2.5 font-mono text-xs text-gray-700">{p.nodeName}</td>
            <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
              <ResourceYamlLink
                target={{ resourceType: 'pod', namespace: p.namespace, name: p.name }}
                onOpen={onViewResourceYaml}
              >
                {p.namespace}/{p.name}
              </ResourceYamlLink>
            </td>
            <td className="px-4 py-2.5 text-xs text-gray-600">{p.ownerKind || '-'}</td>
            <td className="px-4 py-2.5 text-xs text-gray-700">{p.phase}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

interface DrainNodesTabProps {
  nodes: DrainNodeStatus[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const DrainNodesTab: React.FC<DrainNodesTabProps> = ({ nodes, onViewResourceYaml }) => (
  <table className="min-w-full divide-y divide-gray-200 text-sm">
    <thead className="bg-gray-50 text-xs uppercase text-gray-500">
      <tr>
        <th className="px-4 py-2.5 text-left">Node</th>
        <th className="px-4 py-2.5 text-left">Status</th>
        <th className="px-4 py-2.5 text-left">Drain Annotations</th>
        <th className="px-4 py-2.5 text-right">Non-DS Pods</th>
      </tr>
    </thead>
    <tbody className="divide-y divide-gray-100">
      {nodes.map((n) => (
        <tr key={n.name}>
          <td className="px-4 py-2.5 font-mono text-xs font-medium text-gray-900">
            <ResourceYamlLink
              target={{ resourceType: 'node', name: n.name }}
              onOpen={onViewResourceYaml}
            />
          </td>
          <td className="px-4 py-2.5 text-xs space-x-1">
            <span
              className={`px-2 py-0.5 rounded font-medium ${
                n.ready ? 'bg-green-100 text-green-800' : 'bg-red-100 text-red-800'
              }`}
            >
              {n.ready ? 'Ready' : 'NotReady'}
            </span>
            {n.unschedulable && (
              <span className="px-2 py-0.5 rounded bg-yellow-100 text-yellow-800">Cordoned</span>
            )}
          </td>
          <td className="px-4 py-2.5 text-xs text-gray-600">
            {n.maintainStatus ? `maintain=${n.maintainStatus}` : ''}
            {n.drainRequested ? ' drain-requested' : ''}
            {n.drainForced ? ' (forced)' : ''}
            {!n.maintainStatus && !n.drainRequested ? '-' : ''}
          </td>
          <td className="px-4 py-2.5 text-right font-mono text-xs">{n.activePods}</td>
        </tr>
      ))}
    </tbody>
  </table>
);

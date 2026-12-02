import React from 'react';
import { ArrowUpCircle } from 'lucide-react';
import type { UpgradeDetail, UpgradeV2PlanInfo } from '../../../api';
import { ResourceYamlLink, type ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface UpgradeResourcesTabProps {
  upgrades: UpgradeDetail[];
  upgradeV2Plans: UpgradeV2PlanInfo[];
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const UpgradeResourcesTab: React.FC<UpgradeResourcesTabProps> = ({
  upgrades,
  upgradeV2Plans,
  onViewResourceYaml,
}) => {
  if (upgrades.length === 0 && upgradeV2Plans.length === 0) {
    return (
      <div className="p-4 text-center text-sm text-gray-500">
        No Harvester Upgrade or UpgradePlan (V2) resources found.
      </div>
    );
  }

  return (
    <div className="space-y-4">
      {upgradeV2Plans.map((p) => (
        <div key={`${p.namespace}/${p.name}`} className="border border-indigo-200 rounded-lg overflow-hidden">
          <div className="px-4 py-3 bg-indigo-50 border-b flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <ArrowUpCircle className="h-4 w-4 text-indigo-600" />
              <span className="text-xs px-1.5 py-0.5 rounded bg-indigo-600 text-white font-semibold">V2</span>
              <span className="font-mono text-sm font-semibold text-gray-900">
                {p.namespace}/{p.name}
              </span>
              {p.version && <span className="text-xs font-mono text-gray-600">→ {p.version}</span>}
            </div>
            <span className="text-xs px-2.5 py-0.5 rounded-full bg-indigo-100 text-indigo-800 font-medium">
              {p.currentPhase || 'Unknown'}
            </span>
          </div>
          {p.conditions.length > 0 && (
            <div className="p-3 flex flex-wrap gap-2">
              {p.conditions.map((c) => (
                <span
                  key={c.type}
                  title={c.message || c.reason || ''}
                  className={`text-xs px-2 py-1 rounded border ${
                    c.status === 'True'
                      ? 'bg-green-50 border-green-200 text-green-800'
                      : c.status === 'False'
                      ? 'bg-red-50 border-red-200 text-red-800'
                      : 'bg-gray-50 border-gray-200 text-gray-700'
                  }`}
                >
                  {c.type}: {c.status}
                </span>
              ))}
            </div>
          )}
        </div>
      ))}

      {upgrades.map((u) => (
        <div key={`${u.namespace}/${u.name}`} className="border border-gray-200 rounded-lg overflow-hidden">
          <div className="px-4 py-3 bg-gray-50 border-b flex flex-wrap items-center justify-between gap-2">
            <div className="flex items-center gap-2">
              <ArrowUpCircle className="h-4 w-4 text-indigo-600" />
              <ResourceYamlLink
                target={{
                  resourceType: 'upgrades.harvesterhci.io',
                  namespace: u.namespace,
                  name: u.name,
                  label: `Upgrade ${u.namespace}/${u.name}`,
                }}
                onOpen={onViewResourceYaml}
                className="text-sm font-semibold text-gray-900"
              />
              <span className="text-xs font-mono text-gray-600">
                {u.previousVersion || '?'} → {u.targetVersion}
              </span>
            </div>
            <span
              className={`text-xs px-2.5 py-0.5 rounded-full font-medium ${
                u.failed
                  ? 'bg-red-100 text-red-800'
                  : u.completed
                  ? 'bg-green-100 text-green-800'
                  : 'bg-blue-100 text-blue-800'
              }`}
            >
              {u.state}
            </span>
          </div>

          {u.nodeStatuses.length > 0 && (
            <div className="p-3 border-b">
              <div className="text-xs font-semibold text-gray-600 uppercase mb-2">Node Stages</div>
              <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
                {u.nodeStatuses.map((ns) => (
                  <div key={ns.nodeName} className="p-2.5 rounded border border-gray-100 bg-gray-50/50 text-xs">
                    <div className="flex items-center justify-between">
                      <span className="font-mono font-medium text-gray-900">{ns.nodeName}</span>
                      <span className="px-2 py-0.5 rounded bg-indigo-50 text-indigo-800 font-medium">
                        {ns.state || '-'}
                      </span>
                    </div>
                    {(ns.message || ns.reason) && (
                      <p className="text-gray-600 mt-1 break-words">{ns.message || ns.reason}</p>
                    )}
                  </div>
                ))}
              </div>
            </div>
          )}

          {u.conditions.length > 0 && (
            <div className="p-3">
              <div className="text-xs font-semibold text-gray-600 uppercase mb-2">Conditions</div>
              <div className="flex flex-wrap gap-2">
                {u.conditions.map((c) => (
                  <span
                    key={c.type}
                    title={c.message || c.reason || ''}
                    className={`text-xs px-2 py-1 rounded border ${
                      c.status === 'True'
                        ? 'bg-green-50 border-green-200 text-green-800'
                        : c.status === 'False'
                        ? 'bg-red-50 border-red-200 text-red-800'
                        : 'bg-gray-50 border-gray-200 text-gray-700'
                    }`}
                  >
                    {c.type}: {c.status}
                  </span>
                ))}
              </div>
            </div>
          )}
        </div>
      ))}
    </div>
  );
};

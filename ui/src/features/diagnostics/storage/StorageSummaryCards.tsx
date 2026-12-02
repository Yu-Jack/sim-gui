import React from 'react';
import { HardDrive, Server, Layers, Database } from 'lucide-react';
import type { StorageSummary } from '../../../api';

export type StorageDetailTab = 'volumes' | 'disks' | 'replicas' | 'pvcs';

interface StorageSummaryCardsProps {
  summary: StorageSummary;
  activeTab: StorageDetailTab;
  onSelectTab: (tab: StorageDetailTab) => void;
}

export const StorageSummaryCards: React.FC<StorageSummaryCardsProps> = ({
  summary,
  activeTab,
  onSelectTab,
}) => (
  <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
    <button
      onClick={() => onSelectTab('disks')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
        activeTab === 'disks' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>Longhorn Nodes / Disks</span>
        <Server className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span className="text-2xl font-bold text-gray-900">
          {summary.longhornNodesReady}/{summary.longhornNodesTotal}
        </span>
        <span className="text-xs text-gray-500">nodes ready</span>
      </div>
      {summary.disksUnhealthy > 0 && (
        <p className="text-xs text-red-600 mt-1">{summary.disksUnhealthy} disk(s) unhealthy/full</p>
      )}
    </button>

    <button
      onClick={() => onSelectTab('volumes')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
        activeTab === 'volumes' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>Longhorn Volumes</span>
        <HardDrive className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span className="text-2xl font-bold text-gray-900">{summary.volumesTotal}</span>
        <span className="text-xs text-green-700">{summary.volumesHealthy} healthy</span>
      </div>
      {(summary.volumesFaulted > 0 || summary.volumesDegraded > 0) && (
        <p className="text-xs text-red-600 mt-1">
          {summary.volumesFaulted} faulted · {summary.volumesDegraded} degraded
        </p>
      )}
    </button>

    <button
      onClick={() => onSelectTab('replicas')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
        activeTab === 'replicas' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>Failed Replicas</span>
        <Layers className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span
          className={`text-2xl font-bold ${
            summary.replicasFailed > 0 ? 'text-red-600' : 'text-gray-900'
          }`}
        >
          {summary.replicasFailed}
        </span>
        <span className="text-xs text-gray-500">/ {summary.replicasTotal} total</span>
      </div>
    </button>

    <button
      onClick={() => onSelectTab('pvcs')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 ${
        activeTab === 'pvcs' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>Unbound PVCs</span>
        <Database className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span
          className={`text-2xl font-bold ${
            summary.pvcsUnbound > 0 ? 'text-yellow-700' : 'text-gray-900'
          }`}
        >
          {summary.pvcsUnbound}
        </span>
        <span className="text-xs text-gray-500">/ {summary.pvcsTotal} total</span>
      </div>
    </button>
  </div>
);

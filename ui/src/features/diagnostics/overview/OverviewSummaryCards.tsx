import React from 'react';
import { Server, Box, HardDrive, Monitor, Bell } from 'lucide-react';
import type { OverviewSummary } from '../../../api';

export type OverviewDetailTab =
  | 'nodes'
  | 'cpuModels'
  | 'pods'
  | 'volumes'
  | 'vms'
  | 'upgrades'
  | 'events';

interface OverviewSummaryCardsProps {
  summary: OverviewSummary;
  activeTab: OverviewDetailTab;
  onSelectTab: (tab: OverviewDetailTab) => void;
}

export const OverviewSummaryCards: React.FC<OverviewSummaryCardsProps> = ({
  summary,
  activeTab,
  onSelectTab,
}) => (
  <div className="grid grid-cols-2 md:grid-cols-5 gap-3">
    <button
      onClick={() => onSelectTab('nodes')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
        activeTab === 'nodes' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>Nodes</span>
        <Server className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span className="text-2xl font-bold text-gray-900">
          {summary.nodesReady}/{summary.nodesTotal}
        </span>
        <span className="text-xs text-gray-500">Ready</span>
      </div>
      {summary.nodesNotReady > 0 && (
        <p className="text-xs text-red-600 mt-1">{summary.nodesNotReady} NotReady</p>
      )}
      {summary.nodesUnschedulable > 0 && (
        <p className="text-xs text-yellow-700 mt-0.5">{summary.nodesUnschedulable} Cordoned</p>
      )}
    </button>

    <button
      onClick={() => onSelectTab('pods')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
        activeTab === 'pods' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>Unhealthy Pods</span>
        <Box className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span
          className={`text-2xl font-bold ${
            summary.podsUnhealthy > 0 ? 'text-red-600' : 'text-gray-900'
          }`}
        >
          {summary.podsUnhealthy}
        </span>
        <span className="text-xs text-gray-500">/ {summary.podsTotal} total</span>
      </div>
    </button>

    <button
      onClick={() => onSelectTab('volumes')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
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
          {summary.volumesFaulted > 0 ? `${summary.volumesFaulted} faulted ` : ''}
          {summary.volumesDegraded > 0 ? `${summary.volumesDegraded} degraded` : ''}
        </p>
      )}
    </button>

    <button
      onClick={() => onSelectTab('vms')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
        activeTab === 'vms' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>VirtualMachines</span>
        <Monitor className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span className="text-2xl font-bold text-gray-900">{summary.vmsTotal}</span>
        <span className="text-xs text-gray-500">{summary.vmsRunning} running</span>
      </div>
      {summary.vmsAbnormal > 0 && (
        <p className="text-xs text-yellow-700 mt-1">
          {summary.vmsAbnormal} abnormal
          {(summary.vmsShouldBeRunning ?? 0) > 0 &&
            ` (${summary.vmsShouldBeRunning} stopped but should run)`}
        </p>
      )}
    </button>

    <button
      onClick={() => onSelectTab('events')}
      className={`text-left p-4 rounded-lg border bg-white hover:border-indigo-400 transition-colors ${
        activeTab === 'events' ? 'ring-2 ring-indigo-500 border-indigo-500' : 'border-gray-200'
      }`}
    >
      <div className="flex items-center justify-between text-gray-500 text-xs font-medium">
        <span>Warning Events</span>
        <Bell className="h-4 w-4" />
      </div>
      <div className="mt-2 flex items-baseline gap-2">
        <span
          className={`text-2xl font-bold ${
            summary.warningEventsTotal > 0 ? 'text-yellow-700' : 'text-gray-900'
          }`}
        >
          {summary.warningEventsTotal}
        </span>
        <span className="text-xs text-gray-500">warnings</span>
      </div>
      {summary.simArtifactEvents > 0 && (
        <p
          className="text-xs text-gray-500 mt-1"
          title="Events newer than the bundle creation time were emitted by the simulator and are hidden"
        >
          {summary.simArtifactEvents} simulator events hidden
        </p>
      )}
    </button>
  </div>
);

import React, { useMemo } from 'react';
import { CheckCircle2, Monitor } from 'lucide-react';
import type { PodInfo, MigrationInfo } from '../../api';
import type { VMSelection } from '../../types';
import { tokenizeYamlLines, renderYamlTokens } from '../../utils/yamlHighlight';

type TimelineItem =
  | { type: 'pod'; time: Date; data: PodInfo }
  | { type: 'migration'; time: Date; data: MigrationInfo };

interface MigrationTimelineProps {
  namespace: string;
  vmName: string;
  pods: PodInfo[];
  migrations: MigrationInfo[];
  selectedPod: string;
  selectedMigrationYaml: string | null;
  onSelectPod: (podName: string) => void;
  onSelectMigrationYaml: (yaml: string) => void;
  onOpenVM?: (selection: VMSelection) => void;
}

export const MigrationTimeline: React.FC<MigrationTimelineProps> = ({
  namespace,
  vmName,
  pods,
  migrations,
  selectedPod,
  selectedMigrationYaml,
  onSelectPod,
  onSelectMigrationYaml,
  onOpenVM,
}) => {
  const timeline = useMemo<TimelineItem[]>(() => {
    const items: TimelineItem[] = [
      ...pods.map((pod) => ({ type: 'pod' as const, time: new Date(pod.creationTime), data: pod })),
      ...migrations.map((migration) => ({
        type: 'migration' as const,
        time: new Date(migration.creationTime),
        data: migration,
      })),
    ];
    return items.sort((a, b) => b.time.getTime() - a.time.getTime());
  }, [pods, migrations]);

  const tokenizedMigrationYaml = useMemo(
    () => (selectedMigrationYaml ? tokenizeYamlLines(selectedMigrationYaml.split('\n')) : []),
    [selectedMigrationYaml]
  );

  return (
    <>
      <div className="bg-white shadow rounded-lg p-6">
        <div className="flex items-center justify-between gap-3 mb-4 flex-wrap">
          <h3 className="text-lg font-medium text-gray-900">Timeline for VM: {vmName}</h3>
          {onOpenVM && namespace.trim() && vmName.trim() && (
            <button
              type="button"
              onClick={() => onOpenVM({ namespace: namespace.trim(), vmName: vmName.trim() })}
              className="inline-flex items-center text-sm font-medium text-indigo-600 hover:text-indigo-800 hover:underline"
            >
              <Monitor className="h-4 w-4 mr-1.5" />
              Inspect VM →
            </button>
          )}
        </div>
        <div className="space-y-2">
          {timeline.map((item, idx) => {
            if (item.type === 'pod') {
              const pod = item.data;
              const relatedMigrations = migrations.filter(
                (m) => m.sourcePod === pod.name || m.targetPod === pod.name
              );
              return (
                <div key={`pod-${pod.name}-${idx}`}>
                  <button
                    onClick={() => onSelectPod(pod.name)}
                    className={`w-full text-left px-4 py-3 rounded-lg border transition-colors ${
                      selectedPod === pod.name
                        ? 'border-indigo-500 bg-indigo-50'
                        : 'border-gray-200 hover:border-indigo-300 hover:bg-gray-50'
                    }`}
                  >
                    <div className="flex items-center justify-between">
                      <div className="flex flex-col">
                        <span className="font-mono text-sm">{pod.name}</span>
                        <span className="text-xs text-gray-500 mt-1">
                          Created: {new Date(pod.creationTime).toISOString()}
                        </span>
                        {relatedMigrations.length > 0 && (
                          <div className="text-xs text-blue-600 mt-1">
                            {relatedMigrations
                              .map((m) => {
                                if (m.sourcePod === pod.name) return `→ Migrated to ${m.targetPod}`;
                                if (m.targetPod === pod.name) return `← Migrated from ${m.sourcePod}`;
                                return null;
                              })
                              .filter(Boolean)
                              .join(' • ')}
                          </div>
                        )}
                      </div>
                      {selectedPod === pod.name && <CheckCircle2 className="h-5 w-5 text-indigo-600" />}
                    </div>
                  </button>
                </div>
              );
            }

            const migration = item.data;
            return (
              <div key={`migration-${migration.name}-${idx}`} className="ml-4">
                <button
                  onClick={() => onSelectMigrationYaml(migration.yaml)}
                  className={`w-full text-left px-4 py-3 rounded-lg border-2 border-dashed transition-colors ${
                    selectedMigrationYaml === migration.yaml
                      ? 'border-purple-500 bg-purple-50'
                      : 'border-purple-200 hover:border-purple-400 hover:bg-purple-50'
                  }`}
                >
                  <div className="flex flex-col">
                    <span className="font-mono text-sm text-purple-700">🔄 {migration.name}</span>
                    <span className="text-xs text-gray-500 mt-1">
                      Created: {new Date(migration.creationTime).toISOString()}
                    </span>
                    <span className="text-xs text-purple-600 mt-1">
                      {migration.sourcePod} → {migration.targetPod}
                    </span>
                  </div>
                </button>
              </div>
            );
          })}
        </div>
      </div>

      {selectedMigrationYaml && (
        <div className="bg-white shadow rounded-lg p-6">
          <h3 className="text-lg font-medium text-gray-900 mb-4">Migration YAML</h3>
          <pre className="bg-gray-950 text-gray-100 p-4 rounded-lg overflow-x-auto text-xs font-mono leading-relaxed">
            {tokenizedMigrationYaml.map((tokens, idx) => (
              <React.Fragment key={idx}>
                {renderYamlTokens(tokens)}
                {idx < tokenizedMigrationYaml.length - 1 ? '\n' : ''}
              </React.Fragment>
            ))}
          </pre>
        </div>
      )}
    </>
  );
};

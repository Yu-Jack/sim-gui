import React from 'react';
import { CheckCircle2, XCircle, AlertCircle } from 'lucide-react';
import type { LiveMigrationCheckResult } from '../../api';

interface CompatibilityResultPanelProps {
  result: LiveMigrationCheckResult;
}

export const CompatibilityResultPanel: React.FC<CompatibilityResultPanelProps> = ({ result }) => {
  const allNodes = result.nodeResults.map((n) => n.nodeName).sort();
  const incompatibilityMap = new Map<string, Map<string, Array<{ key: string; value: string }>>>();
  result.nodeToNodeCompatibilities?.forEach((item) => {
    if (!incompatibilityMap.has(item.sourceNode)) {
      incompatibilityMap.set(item.sourceNode, new Map());
    }
    incompatibilityMap.get(item.sourceNode)?.set(item.targetNode, item.missingLabels);
  });

  const hasNodeToNodeIssues = Boolean(
    result.nodeToNodeCompatibilities && result.nodeToNodeCompatibilities.length > 0
  );

  return (
    <div className="bg-white shadow rounded-lg p-6">
      <div className="space-y-4">
        {!result.error && (
          <div className="border-b pb-4">
            <h4 className="text-md font-medium text-gray-900 mb-3">
              Node-to-Node Compatibility (KubeVirt Labels)
            </h4>
            {!hasNodeToNodeIssues ? (
              <div className="bg-green-50 border-l-4 border-green-400 p-4">
                <div className="flex">
                  <div className="flex-shrink-0">
                    <CheckCircle2 className="h-5 w-5 text-green-400" aria-hidden="true" />
                  </div>
                  <div className="ml-3">
                    <p className="text-sm text-green-700">
                      All Matched: All nodes are compatible with each other regarding{' '}
                      <code className="font-bold">*.node.kubevirt.io/*</code> labels.
                    </p>
                  </div>
                </div>
              </div>
            ) : (
              <div className="overflow-x-auto">
                <table className="min-w-full divide-y divide-gray-200 border">
                  <thead className="bg-gray-50">
                    <tr>
                      <th className="px-4 py-3 text-left text-xs font-medium text-gray-500 uppercase tracking-wider border-r bg-gray-100 sticky left-0 z-10">
                        <div className="flex flex-col items-start">
                          <span>Source ↓ \ Target →</span>
                        </div>
                      </th>
                      {allNodes.map((node) => (
                        <th
                          key={node}
                          className="px-4 py-3 text-center text-xs font-medium text-gray-500 uppercase tracking-wider border-r min-w-[150px]"
                        >
                          {node}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="bg-white divide-y divide-gray-200">
                    {allNodes.map((source) => (
                      <tr key={source}>
                        <td className="px-4 py-3 whitespace-nowrap text-sm font-medium text-gray-900 border-r bg-gray-50 sticky left-0 z-10">
                          {source}
                        </td>
                        {allNodes.map((target) => {
                          if (source === target) {
                            return (
                              <td
                                key={target}
                                className="px-4 py-3 text-center text-gray-400 bg-gray-100 border-r"
                              >
                                <span className="text-xl">×</span>
                              </td>
                            );
                          }
                          const errors = incompatibilityMap.get(source)?.get(target);
                          if (errors) {
                            return (
                              <td
                                key={target}
                                className="px-4 py-3 text-sm text-red-600 border-r bg-red-50 align-top"
                              >
                                <div className="flex flex-col gap-1 max-h-40 overflow-y-auto">
                                  {errors.map((e, i) => (
                                    <div
                                      key={i}
                                      className="text-xs bg-white border border-red-200 rounded px-2 py-1"
                                      title={`${e.key}: ${e.value}`}
                                    >
                                      <div className="font-semibold break-all">{e.key}</div>
                                      <div className="text-gray-500 truncate">Missing: {e.value}</div>
                                    </div>
                                  ))}
                                </div>
                              </td>
                            );
                          }
                          return (
                            <td key={target} className="px-4 py-3 text-center text-green-600 border-r">
                              <CheckCircle2 className="h-6 w-6 mx-auto text-green-500" />
                            </td>
                          );
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </div>
        )}

        {!result.error &&
          (!result.nodeSelector ||
            !Object.keys(result.nodeSelector).includes('kubernetes.io/hostname')) && (
            <div className="bg-yellow-50 border-l-4 border-yellow-400 p-4">
              <div className="flex">
                <div className="flex-shrink-0">
                  <AlertCircle className="h-5 w-5 text-yellow-400" aria-hidden="true" />
                </div>
                <div className="ml-3">
                  <p className="text-sm text-yellow-700">
                    Warning: This pod does not have a{' '}
                    <code className="font-bold">kubernetes.io/hostname</code> node selector.
                  </p>
                </div>
              </div>
            </div>
          )}

        {result.error ? (
          <div className="flex items-center gap-2 text-red-600">
            <XCircle className="h-5 w-5" />
            <span className="font-medium">{result.error}</span>
          </div>
        ) : (
          <>
            <div className="border-b pb-4">
              <h4 className="text-md font-medium text-gray-900 mb-2">Pod: {result.podName}</h4>
              {result.nodeSelector && Object.keys(result.nodeSelector).length > 0 ? (
                <div className="bg-gray-50 rounded p-3 mt-2">
                  <p className="text-sm font-medium text-gray-700 mb-2">Node Selector:</p>
                  <div className="space-y-1">
                    {Object.entries(result.nodeSelector).map(([key, value]) => (
                      <div key={key} className="text-sm font-mono">
                        <span className="text-indigo-600">{key}</span>:{' '}
                        <span className="text-gray-900">{value}</span>
                      </div>
                    ))}
                  </div>
                </div>
              ) : (
                <p className="text-sm text-gray-500 italic">No node selector defined</p>
              )}
            </div>

            <div>
              <h4 className="text-md font-medium text-gray-900 mb-3">
                Node Compatibility ({result.nodeResults.length} nodes)
              </h4>
              <div className="space-y-3">
                {result.nodeResults.map((node, idx) => (
                  <div
                    key={idx}
                    className={`border rounded-lg p-4 ${
                      node.matches ? 'border-green-200 bg-green-50' : 'border-red-200 bg-red-50'
                    }`}
                  >
                    <div className="flex items-start justify-between">
                      <div className="flex items-center gap-2">
                        {node.matches ? (
                          <CheckCircle2 className="h-5 w-5 text-green-600 flex-shrink-0 mt-0.5" />
                        ) : (
                          <XCircle className="h-5 w-5 text-red-600 flex-shrink-0 mt-0.5" />
                        )}
                        <div>
                          <p className="font-medium text-gray-900">{node.nodeName}</p>
                          {node.matches ? (
                            <p className="text-sm text-green-700">✓ All selectors matched</p>
                          ) : (
                            <div className="mt-2">
                              <p className="text-sm font-medium text-red-700 mb-1">
                                Missing labels:
                              </p>
                              <div className="space-y-1">
                                {node.missingLabels.map((label, labelIdx) => (
                                  <div
                                    key={labelIdx}
                                    className="text-sm font-mono bg-white border border-red-200 rounded px-2 py-1 inline-block mr-2"
                                  >
                                    <span className="text-red-700">{label.key}</span>:{' '}
                                    <span className="text-gray-700">{label.value}</span>
                                  </div>
                                ))}
                              </div>
                            </div>
                          )}
                        </div>
                      </div>
                    </div>
                  </div>
                ))}
              </div>
            </div>
          </>
        )}
      </div>
    </div>
  );
};

import React, { useState, useMemo } from 'react';
import { diffLines } from 'diff';
import type { ResourceHistoryResult } from '../../api';
import { tokenizeYamlLines, renderYamlTokens } from '../../utils/yamlHighlight';
import { DiffView } from './DiffView';
import { LabelDiffView } from './LabelDiffView';

interface ResourceDetailViewProps {
  result: ResourceHistoryResult;
  allResults: ResourceHistoryResult[];
  index: number;
}

export const ResourceDetailView: React.FC<ResourceDetailViewProps> = ({
  result,
  allResults,
  index,
}) => {
  const [viewMode, setViewMode] = useState<'raw' | 'diff' | 'labels'>(
    allResults.length > 1 && index > 0 ? 'diff' : 'raw'
  );
  const [compareVersionId, setCompareVersionId] = useState<string>(
    index > 0 ? allResults[index - 1].versionID : ''
  );

  const compareResult = allResults.find((r) => r.versionID === compareVersionId);
  const [labelPrefixInput, setLabelPrefixInput] = useState('');
  const labelPrefixes = useMemo(
    () =>
      labelPrefixInput
        .split(',')
        .map((p) => p.trim())
        .filter(Boolean),
    [labelPrefixInput],
  );

  const diffStats = useMemo(() => {
    if (!compareResult || !result.content || !compareResult.content) return null;
    const diff = diffLines(compareResult.content, result.content);
    let added = 0;
    let removed = 0;
    diff.forEach((part) => {
      if (part.added) added += part.count || 0;
      if (part.removed) removed += part.count || 0;
    });
    return { added, removed };
  }, [compareResult, result.content]);

  const tokenizedYaml = useMemo(
    () => (result.status === 'found' ? tokenizeYamlLines(result.content.split('\n')) : []),
    [result.status, result.content]
  );

  return (
    <div className="mt-6 border rounded-md overflow-hidden bg-white shadow-sm">
      <div className="px-4 py-3 bg-gray-50 border-b flex justify-between items-center">
        <div className="flex items-center gap-4">
          <h4 className="font-medium text-gray-900">Details for {result.versionID}</h4>
          {diffStats && (
            <span className="text-xs font-medium flex gap-1">
              <span className="text-green-600">+{diffStats.added}</span>
              <span className="text-red-600">-{diffStats.removed}</span>
            </span>
          )}
          <span
            className={`text-xs px-2 py-1 rounded-full ${
              result.status === 'found'
                ? 'bg-green-100 text-green-800'
                : result.status === 'not_found'
                ? 'bg-yellow-100 text-yellow-800'
                : result.status === 'stopped'
                ? 'bg-gray-100 text-gray-800'
                : 'bg-red-100 text-red-800'
            }`}
          >
            {result.status === 'found'
              ? 'Found'
              : result.status === 'not_found'
              ? 'Not Found'
              : result.status === 'stopped'
              ? 'Container Stopped'
              : 'Error'}
          </span>
        </div>

        {result.status === 'found' && (
          <div className="flex items-center gap-3">
            <div className="flex items-center gap-2">
              <label className="text-xs text-gray-600">Compare with:</label>
              <select
                value={compareVersionId}
                onChange={(e) => {
                  setCompareVersionId(e.target.value);
                  if (viewMode === 'raw') setViewMode('diff');
                }}
                className="text-xs border-gray-300 rounded-md shadow-sm focus:border-indigo-500 focus:ring-indigo-500"
              >
                <option value="">None</option>
                {allResults.map(
                  (r) =>
                    r.versionID !== result.versionID && (
                      <option key={r.versionID} value={r.versionID}>
                        {r.versionID}
                      </option>
                    )
                )}
              </select>
            </div>

            <div className="flex bg-gray-200 rounded-lg p-1">
              <button
                onClick={() => setViewMode('raw')}
                className={`px-3 py-1 text-xs font-medium rounded-md transition-colors ${
                  viewMode === 'raw' ? 'bg-white text-gray-900 shadow' : 'text-gray-600 hover:text-gray-900'
                }`}
              >
                YAML
              </button>
              <button
                onClick={() => setViewMode('diff')}
                className={`px-3 py-1 text-xs font-medium rounded-md transition-colors ${
                  viewMode === 'diff' ? 'bg-white text-gray-900 shadow' : 'text-gray-600 hover:text-gray-900'
                }`}
              >
                Diff
              </button>
              <button
                onClick={() => setViewMode('labels')}
                className={`px-3 py-1 text-xs font-medium rounded-md transition-colors ${
                  viewMode === 'labels' ? 'bg-white text-gray-900 shadow' : 'text-gray-600 hover:text-gray-900'
                }`}
                title="Compare only metadata.labels, optionally filtered by key prefix"
              >
                Labels
              </button>
            </div>
          </div>
        )}
      </div>

      {result.status === 'found' && viewMode === 'labels' && (
        <div className="px-4 py-2 border-b bg-white flex items-center gap-2">
          <label className="text-xs text-gray-600 whitespace-nowrap">Label prefixes:</label>
          <input
            type="text"
            value={labelPrefixInput}
            onChange={(e) => setLabelPrefixInput(e.target.value)}
            placeholder="cpu-model.node.kubevirt.io/, cpu-feature.node.kubevirt.io/ (empty = all labels)"
            className="flex-1 text-xs font-mono border border-gray-300 rounded-md px-2 py-1 focus:border-indigo-500 focus:ring-indigo-500"
          />
        </div>
      )}

      <div className="p-0">
        {result.status === 'found' ? (
          viewMode === 'labels' ? (
            <LabelDiffView
              oldLabels={compareResult?.status === 'found' ? compareResult.labels : undefined}
              newLabels={result.labels}
              prefixes={labelPrefixes}
              compareVersionId={compareResult?.versionID}
            />
          ) : viewMode === 'diff' && compareResult ? (
            <DiffView oldText={compareResult.content || ''} newText={result.content} />
          ) : (
            <pre className="p-4 bg-gray-950 text-gray-100 text-xs overflow-x-auto font-mono leading-relaxed">
              {tokenizedYaml.map((tokens, idx) => (
                <React.Fragment key={idx}>
                  {renderYamlTokens(tokens)}
                  {idx < tokenizedYaml.length - 1 ? '\n' : ''}
                </React.Fragment>
              ))}
            </pre>
          )
        ) : (
          <div className="p-8 text-center text-gray-500">
            {result.error || 'Resource not found in this version.'}
          </div>
        )}
      </div>
    </div>
  );
};

import React, { useState, useEffect, useMemo } from 'react';
import { Loader2, Copy, Check, FileCode2, History } from 'lucide-react';
import { getResourceYaml } from '../api';
import { useToast } from '../contexts/ToastContext';
import { ContextDrawer } from './ContextDrawer';
import { escapeRegExp } from '../utils/highlight';
import { tokenizeYamlLines, renderYamlTokens } from '../utils/yamlHighlight';
import { extractApiError } from '../utils/errors';
import type { ResourceHistorySelection } from '../types';

export interface ResourceYamlTarget {
  resourceType: string;
  name: string;
  namespace?: string;
  label?: string;
}

export const ResourceYamlLink: React.FC<{
  target: ResourceYamlTarget;
  onOpen?: (target: ResourceYamlTarget) => void;
  className?: string;
  truncate?: boolean;
  children?: React.ReactNode;
}> = ({ target, onOpen, className = '', truncate = false, children }) => {
  const display = children ?? target.name;
  if (!onOpen) {
    return <span className={`${truncate ? 'truncate ' : ''}${className}`}>{display}</span>;
  }
  return (
    <button
      type="button"
      onClick={(e) => {
        e.stopPropagation();
        onOpen(target);
      }}
      className={`inline-flex items-center gap-1 max-w-full min-w-0 text-left font-mono hover:text-indigo-700 hover:underline group ${className}`}
      title={`View YAML (${target.resourceType}${target.namespace ? ` -n ${target.namespace}` : ''} ${target.name})`}
    >
      <span className={`min-w-0 ${truncate ? 'truncate' : ''}`}>{display}</span>
      <FileCode2 className="h-3 w-3 text-gray-400 group-hover:text-indigo-600 shrink-0" />
    </button>
  );
};

interface ResourceYamlDrawerProps {
  workspaceName: string;
  versionID: string;
  target: ResourceYamlTarget;
  onClose: () => void;
  onCompareAcrossVersions?: (selection: ResourceHistorySelection) => void;
}

// Strips metadata.managedFields block from Kubernetes YAML for cleaner reading.
function stripManagedFields(yamlText: string): string {
  const lines = yamlText.split('\n');
  const out: string[] = [];
  let skipping = false;
  let managedIndent = -1;

  for (const line of lines) {
    if (!skipping) {
      const match = line.match(/^(\s*)managedFields:\s*(\[\])?\s*$/);
      if (match) {
        if (match[2]) {
          continue;
        }
        skipping = true;
        managedIndent = match[1].length;
        continue;
      }
      out.push(line);
    } else {
      if (line.trim() === '') {
        continue;
      }
      const indent = line.length - line.trimStart().length;
      if (indent <= managedIndent) {
        skipping = false;
        out.push(line);
      }
    }
  }
  return out.join('\n');
}

export const ResourceYamlDrawer: React.FC<ResourceYamlDrawerProps> = ({
  workspaceName,
  versionID,
  target,
  onClose,
  onCompareAcrossVersions,
}) => {
  const [rawYaml, setRawYaml] = useState<string>('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState('');
  const [hideManagedFields, setHideManagedFields] = useState(true);
  const [copiedYaml, setCopiedYaml] = useState(false);
  const { showSuccess, showError } = useToast();

  useEffect(() => {
    let cancelled = false;

    const load = async () => {
      setLoading(true);
      setError(null);
      try {
        const res = await getResourceYaml(
          workspaceName,
          versionID,
          target.resourceType,
          target.name,
          target.namespace
        );
        if (!cancelled) {
          setRawYaml(res.yaml);
        }
      } catch (err: unknown) {
        if (!cancelled) {
          setError(extractApiError(err, 'Failed to fetch resource YAML'));
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    };

    load();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, versionID, target.resourceType, target.name, target.namespace]);

  const displayedYaml = useMemo(
    () => (hideManagedFields ? stripManagedFields(rawYaml) : rawYaml),
    [rawYaml, hideManagedFields]
  );

  const lines = useMemo(
    () => (displayedYaml ? displayedYaml.split('\n') : []),
    [displayedYaml]
  );

  const tokenizedLines = useMemo(() => tokenizeYamlLines(lines), [lines]);

  const matchCount = useMemo(() => {
    const trimmed = searchQuery.trim();
    if (!trimmed || !displayedYaml) return 0;
    const regex = new RegExp(escapeRegExp(trimmed), 'gi');
    return (displayedYaml.match(regex) || []).length;
  }, [displayedYaml, searchQuery]);

  const handleCopyYaml = async () => {
    if (!displayedYaml) return;
    try {
      await navigator.clipboard.writeText(displayedYaml);
      setCopiedYaml(true);
      showSuccess('Copied YAML to clipboard');
      setTimeout(() => setCopiedYaml(false), 1500);
    } catch {
      showError('Failed to copy YAML');
    }
  };

  const title =
    target.label ||
    (target.namespace
      ? `${target.resourceType} ${target.namespace}/${target.name}`
      : `${target.resourceType} ${target.name}`);

  return (
    <ContextDrawer
      icon={<FileCode2 className="h-4 w-4 text-indigo-600 shrink-0" />}
      title={title}
      badge={versionID}
      searchQuery={searchQuery}
      onSearchQueryChange={setSearchQuery}
      searchPlaceholder="Search & highlight in YAML..."
      onClose={onClose}
      headerActions={
        <>
          {onCompareAcrossVersions && (
            <button
              type="button"
              onClick={() => {
                onClose();
                onCompareAcrossVersions({
                  namespace: target.namespace || 'default',
                  resourceType: target.resourceType,
                  resourceName: target.name,
                });
              }}
              className="inline-flex items-center px-2.5 py-1.5 border border-indigo-200 text-xs font-medium rounded-md text-indigo-700 bg-indigo-50 hover:bg-indigo-100"
              title="Compare this resource across all workspace versions"
            >
              <History className="h-3.5 w-3.5 mr-1" />
              Compare Versions
            </button>
          )}
          <button
            type="button"
            onClick={handleCopyYaml}
            disabled={!displayedYaml}
            className="inline-flex items-center px-2.5 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
          >
            {copiedYaml ? (
              <Check className="h-3.5 w-3.5 mr-1 text-green-600" />
            ) : (
              <Copy className="h-3.5 w-3.5 mr-1" />
            )}
            Copy YAML
          </button>
        </>
      }
      toolbarRight={
        <div className="flex items-center gap-3 text-xs text-gray-600">
          {searchQuery.trim() && (
            <span className="font-mono text-amber-700 bg-amber-50 border border-amber-200 px-2 py-0.5 rounded">
              {matchCount} match{matchCount === 1 ? '' : 'es'}
            </span>
          )}
          <label className="inline-flex items-center gap-1.5 cursor-pointer select-none">
            <input
              type="checkbox"
              checked={hideManagedFields}
              onChange={(e) => setHideManagedFields(e.target.checked)}
              className="rounded border-gray-300 text-indigo-600 focus:ring-indigo-500"
            />
            Hide managedFields
          </label>
          {lines.length > 0 && (
            <span className="font-mono text-gray-500">{lines.length} lines</span>
          )}
        </div>
      }
    >
      {loading && (
        <div className="h-full flex items-center justify-center gap-2 text-gray-400">
          <Loader2 className="h-4 w-4 animate-spin" />
          Loading YAML...
        </div>
      )}

      {error && (
        <div className="p-4 m-4 rounded bg-red-950/60 border border-red-800 text-red-200">
          {error}
        </div>
      )}

      {!loading && !error && tokenizedLines.length > 0 && (
        <div className="py-2">
          {tokenizedLines.map((tokens, idx) => (
            <div
              key={idx}
              className="px-4 py-0.5 flex items-start gap-3 whitespace-pre-wrap break-all hover:bg-gray-900/80"
            >
              <span className="select-none shrink-0 w-12 text-right text-gray-500">
                {idx + 1}
              </span>
              <span className="flex-1">
                {renderYamlTokens(tokens, searchQuery)}
              </span>
            </div>
          ))}
        </div>
      )}
    </ContextDrawer>
  );
};

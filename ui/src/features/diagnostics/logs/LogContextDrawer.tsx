import React, { useState, useEffect, useRef, useCallback, useMemo } from 'react';
import {
  Loader2,
  Copy,
  Check,
  ExternalLink,
  ChevronUp,
  ChevronDown,
  FileText,
} from 'lucide-react';
import { getDiagnosticsLogContent, type LogContentResult } from '../../../api';
import { useToast } from '../../../contexts/ToastContext';
import { ContextDrawer } from '../../../components/ContextDrawer';
import { renderHighlightedText } from '../../../utils/highlight';
import { isYamlPath, tokenizeYamlLines, renderYamlTokens } from '../../../utils/yamlHighlight';
import { extractApiError } from '../shared/utils';

interface LogContextDrawerProps {
  workspaceName: string;
  versionID: string;
  relativePath: string;
  targetLine: number;
  initialQuery?: string;
  onClose: () => void;
  onOpenInNodeExplorer?: (path: string, line: number, query?: string) => void;
}

export const LogContextDrawer: React.FC<LogContextDrawerProps> = ({
  workspaceName,
  versionID,
  relativePath,
  targetLine,
  initialQuery = '',
  onClose,
  onOpenInNodeExplorer,
}) => {
  const [result, setResult] = useState<LogContentResult | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState<'earlier' | 'later' | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [highlightQuery, setHighlightQuery] = useState(initialQuery);
  const [copiedPath, setCopiedPath] = useState(false);
  const [copiedContent, setCopiedContent] = useState(false);
  const targetLineRef = useRef<HTMLDivElement | null>(null);
  const hasScrolledRef = useRef(false);
  const { showSuccess, showError } = useToast();

  useEffect(() => {
    let cancelled = false;
    hasScrolledRef.current = false;

    const loadInitial = async () => {
      setLoading(true);
      setError(null);
      try {
        const data = await getDiagnosticsLogContent(workspaceName, versionID, {
          path: relativePath,
          aroundLine: targetLine,
          contextLines: 50,
        });
        if (!cancelled) {
          setResult(data);
        }
      } catch (err: unknown) {
        if (!cancelled) {
          setError(extractApiError(err, 'Failed to load log context'));
        }
      } finally {
        if (!cancelled) {
          setLoading(false);
        }
      }
    };

    loadInitial();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, versionID, relativePath, targetLine]);

  useEffect(() => {
    if (!loading && result && targetLineRef.current && !hasScrolledRef.current) {
      hasScrolledRef.current = true;
      targetLineRef.current.scrollIntoView({ block: 'center' });
    }
  }, [loading, result]);

  const loadRange = useCallback(
    async (direction: 'earlier' | 'later') => {
      if (!result || loadingMore) return;
      const step = 100;
      const nextStart =
        direction === 'earlier' ? Math.max(1, result.startLine - step) : result.startLine;
      const nextEnd = direction === 'later' ? result.endLine + step : result.endLine;

      setLoadingMore(direction);
      try {
        const data = await getDiagnosticsLogContent(workspaceName, versionID, {
          path: relativePath,
          startLine: nextStart,
          endLine: nextEnd,
        });
        setResult(data);
      } catch (err: unknown) {
        showError(extractApiError(err, 'Failed to load additional lines'));
      } finally {
        setLoadingMore(null);
      }
    },
    [result, loadingMore, workspaceName, versionID, relativePath, showError]
  );

  const handleCopyPath = async () => {
    try {
      await navigator.clipboard.writeText(relativePath);
      setCopiedPath(true);
      showSuccess(`Copied path: ${relativePath}`);
      setTimeout(() => setCopiedPath(false), 1500);
    } catch {
      showError('Failed to copy path');
    }
  };

  const handleCopyVisible = async () => {
    if (!result) return;
    try {
      await navigator.clipboard.writeText(result.content);
      setCopiedContent(true);
      showSuccess('Copied visible log lines');
      setTimeout(() => setCopiedContent(false), 1500);
    } catch {
      showError('Failed to copy log content');
    }
  };

  const lines = useMemo(
    () => (result && result.content !== '' ? result.content.split('\n') : []),
    [result]
  );
  const yamlFile = isYamlPath(relativePath);
  const tokenizedYamlLines = useMemo(
    () => (yamlFile ? tokenizeYamlLines(lines) : null),
    [yamlFile, lines]
  );
  const canLoadEarlier = Boolean(result && result.startLine > 1);
  const canLoadLater = Boolean(
    result && (result.totalLines === 0 || result.endLine < result.totalLines)
  );

  return (
    <ContextDrawer
      icon={<FileText className="h-4 w-4 text-indigo-600 shrink-0" />}
      title={relativePath}
      badge={`L${targetLine}`}
      searchQuery={highlightQuery}
      onSearchQueryChange={setHighlightQuery}
      searchPlaceholder="Highlight keyword in visible lines..."
      onClose={onClose}
      headerLeftExtra={
        <button
          type="button"
          onClick={handleCopyPath}
          className="p-1 rounded text-gray-400 hover:text-indigo-700 hover:bg-indigo-50 shrink-0"
          title="Copy file path"
        >
          {copiedPath ? (
            <Check className="h-3.5 w-3.5 text-green-600" />
          ) : (
            <Copy className="h-3.5 w-3.5" />
          )}
        </button>
      }
      headerActions={
        <>
          {onOpenInNodeExplorer && (
            <button
              type="button"
              onClick={() => onOpenInNodeExplorer(relativePath, targetLine, highlightQuery)}
              className="inline-flex items-center px-2.5 py-1.5 text-xs font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700"
              title="Open this file and line in Node Explorer (VS Code)"
            >
              <ExternalLink className="h-3.5 w-3.5 mr-1.5" />
              Open in Node Explorer
            </button>
          )}
          <button
            type="button"
            onClick={handleCopyVisible}
            disabled={!result}
            className="inline-flex items-center px-2.5 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
          >
            {copiedContent ? (
              <Check className="h-3.5 w-3.5 mr-1 text-green-600" />
            ) : (
              <Copy className="h-3.5 w-3.5 mr-1" />
            )}
            Copy Lines
          </button>
        </>
      }
      toolbarRight={
        result && (
          <span className="text-xs text-gray-500 font-mono">
            Showing L{result.startLine}–L{result.endLine}
            {result.totalLines > 0 ? ` of ${result.totalLines} lines` : ''}
          </span>
        )
      }
    >
      {loading && (
        <div className="h-full flex items-center justify-center gap-2 text-gray-400">
          <Loader2 className="h-4 w-4 animate-spin" />
          Loading log context...
        </div>
      )}

      {error && (
        <div className="p-4 m-4 rounded bg-red-950/60 border border-red-800 text-red-200">
          {error}
        </div>
      )}

      {!loading && !error && result && (
        <div className="py-2">
          {canLoadEarlier && (
            <div className="px-4 py-1.5 border-b border-gray-800">
              <button
                type="button"
                onClick={() => loadRange('earlier')}
                disabled={loadingMore !== null}
                className="inline-flex items-center gap-1 text-xs text-indigo-300 hover:text-indigo-200 disabled:opacity-50"
              >
                {loadingMore === 'earlier' ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <ChevronUp className="h-3.5 w-3.5" />
                )}
                Load earlier lines (before L{result.startLine})
              </button>
            </div>
          )}

          <div>
            {lines.map((lineText, idx) => {
              const lineNo = result.startLine + idx;
              const isTarget = lineNo === targetLine;
              return (
                <div
                  key={lineNo}
                  ref={isTarget ? targetLineRef : undefined}
                  className={`px-4 py-0.5 flex items-start gap-3 whitespace-pre-wrap break-all ${
                    isTarget
                      ? 'bg-indigo-900/50 border-l-2 border-indigo-400 text-white'
                      : 'hover:bg-gray-900/80 border-l-2 border-transparent'
                  }`}
                >
                  <span
                    className={`select-none shrink-0 w-14 text-right ${
                      isTarget ? 'text-indigo-300 font-semibold' : 'text-gray-500'
                    }`}
                  >
                    {lineNo}
                  </span>
                  <span className="flex-1">
                    {tokenizedYamlLines
                      ? renderYamlTokens(tokenizedYamlLines[idx], highlightQuery)
                      : renderHighlightedText(lineText, highlightQuery)}
                  </span>
                </div>
              );
            })}
          </div>

          {canLoadLater && (
            <div className="px-4 py-1.5 border-t border-gray-800">
              <button
                type="button"
                onClick={() => loadRange('later')}
                disabled={loadingMore !== null}
                className="inline-flex items-center gap-1 text-xs text-indigo-300 hover:text-indigo-200 disabled:opacity-50"
              >
                {loadingMore === 'later' ? (
                  <Loader2 className="h-3.5 w-3.5 animate-spin" />
                ) : (
                  <ChevronDown className="h-3.5 w-3.5" />
                )}
                Load later lines (after L{result.endLine})
              </button>
            </div>
          )}
        </div>
      )}
    </ContextDrawer>
  );
};

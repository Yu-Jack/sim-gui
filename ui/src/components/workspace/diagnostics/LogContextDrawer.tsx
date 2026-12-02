import React, { useState, useEffect, useRef, useCallback } from 'react';
import {
  X,
  Loader2,
  Copy,
  Check,
  ExternalLink,
  Search,
  ChevronUp,
  ChevronDown,
  FileText,
} from 'lucide-react';
import { getDiagnosticsLogContent, type LogContentResult } from '../../../api/client';
import { useToast } from '../../../contexts/ToastContext';
import { extractApiError } from './utils';

interface LogContextDrawerProps {
  workspaceName: string;
  versionID: string;
  relativePath: string;
  targetLine: number;
  initialQuery?: string;
  onClose: () => void;
  onOpenInNodeExplorer?: (path: string, line: number, query?: string) => void;
}

const escapeRegExp = (str: string) => str.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

const renderHighlightedLine = (text: string, query: string): React.ReactNode => {
  const trimmed = query.trim();
  if (!trimmed) return text;
  const regex = new RegExp(`(${escapeRegExp(trimmed)})`, 'gi');
  const parts = text.split(regex);
  if (parts.length <= 1) return text;
  return parts.map((part, idx) =>
    idx % 2 === 1 ? (
      <mark key={idx} className="bg-amber-400/40 text-amber-100 rounded px-0.5 font-semibold">
        {part}
      </mark>
    ) : (
      <React.Fragment key={idx}>{part}</React.Fragment>
    )
  );
};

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

  // Close on Escape
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [onClose]);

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
      const nextEnd =
        direction === 'later' ? result.endLine + step : result.endLine;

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

  const lines = result && result.content !== '' ? result.content.split('\n') : [];
  const canLoadEarlier = Boolean(result && result.startLine > 1);
  const canLoadLater = Boolean(
    result && (result.totalLines === 0 || result.endLine < result.totalLines)
  );

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/50" onClick={onClose}>
      <div
        className="w-full max-w-5xl bg-white h-full shadow-2xl flex flex-col"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="px-4 py-3 border-b border-gray-200 bg-gray-50 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2 min-w-0">
            <FileText className="h-4 w-4 text-indigo-600 shrink-0" />
            <span
              className="font-mono text-xs font-semibold text-gray-900 truncate select-all"
              title={relativePath}
            >
              {relativePath}
            </span>
            <span className="text-xs px-2 py-0.5 rounded bg-indigo-100 text-indigo-800 font-mono shrink-0">
              L{targetLine}
            </span>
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
          </div>

          <div className="flex items-center gap-2 shrink-0">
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
            <button
              type="button"
              onClick={onClose}
              className="p-1.5 rounded text-gray-500 hover:text-gray-800 hover:bg-gray-200"
              title="Close (Esc)"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        </div>

        {/* Highlight toolbar */}
        <div className="px-4 py-2 border-b border-gray-200 bg-white flex items-center justify-between gap-3 flex-wrap">
          <div className="relative flex-1 min-w-[220px] max-w-md">
            <Search className="h-3.5 w-3.5 text-gray-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
            <input
              type="text"
              value={highlightQuery}
              onChange={(e) => setHighlightQuery(e.target.value)}
              placeholder="Highlight keyword in visible lines..."
              className="w-full pl-8 pr-3 py-1 text-xs font-mono border border-gray-300 rounded-md focus:border-indigo-500 focus:ring-indigo-500"
            />
          </div>
          {result && (
            <span className="text-xs text-gray-500 font-mono">
              Showing L{result.startLine}–L{result.endLine}
              {result.totalLines > 0 ? ` of ${result.totalLines} lines` : ''}
            </span>
          )}
        </div>

        {/* Content */}
        <div className="flex-1 overflow-auto bg-gray-950 text-gray-100 font-mono text-xs">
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
                        {renderHighlightedLine(lineText, highlightQuery)}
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
        </div>
      </div>
    </div>
  );
};

import React from 'react';
import {
  Copy,
  Check,
  FileText,
  AlertTriangle,
  ChevronDown,
  ChevronRight,
  ExternalLink,
  Eye,
} from 'lucide-react';
import type { LogFileMatch } from '../../../api';
import { escapeRegExp } from '../../../utils/highlight';

const DEFAULT_ERROR_HIGHLIGHT_PATTERN =
  /(pleg is not healthy|killed process|i\/o error|call trace|timed out|segfault|error|fatal|panic|oom)/gi;

const renderLogMatchText = (text: string, query?: string): React.ReactNode => {
  const trimmed = query?.trim();
  const regex = trimmed
    ? new RegExp(`(${escapeRegExp(trimmed)})`, 'gi')
    : DEFAULT_ERROR_HIGHLIGHT_PATTERN;

  const parts = text.split(regex);
  if (parts.length <= 1) return text;

  return parts.map((part, idx) =>
    idx % 2 === 1 ? (
      <mark key={idx} className="bg-amber-400/30 text-amber-200 rounded px-0.5 font-semibold">
        {part}
      </mark>
    ) : (
      <React.Fragment key={idx}>{part}</React.Fragment>
    )
  );
};

interface LogMatchCardProps {
  match: LogFileMatch;
  query?: string;
  isExpanded: boolean;
  isCopied: boolean;
  onToggleExpand: (relativePath: string) => void;
  onCopyPath: (relativePath: string) => void;
  onOpenContext: (relativePath: string, lineNumber: number) => void;
  onOpenInNodeExplorer?: (relativePath: string, lineNumber?: number) => void;
}

export const LogMatchCard: React.FC<LogMatchCardProps> = ({
  match: m,
  query,
  isExpanded,
  isCopied,
  onToggleExpand,
  onCopyPath,
  onOpenContext,
  onOpenInNodeExplorer,
}) => (
  <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
    <div className="w-full px-4 py-2.5 bg-gray-50 hover:bg-gray-100/80 border-b border-gray-200 flex items-center justify-between gap-2 flex-wrap transition-colors">
      <div className="flex items-center gap-2 min-w-0 flex-1">
        <button
          type="button"
          onClick={() => onToggleExpand(m.relativePath)}
          className="inline-flex items-center gap-2 text-left shrink-0"
          title={isExpanded ? 'Collapse' : 'Expand'}
        >
          {isExpanded ? (
            <ChevronDown className="h-4 w-4 text-gray-500 shrink-0" />
          ) : (
            <ChevronRight className="h-4 w-4 text-gray-500 shrink-0" />
          )}
          <FileText className="h-4 w-4 text-indigo-600 shrink-0" />
          <span className="text-xs px-2 py-0.5 rounded bg-gray-200 text-gray-700 font-medium uppercase shrink-0">
            {m.source}
          </span>
        </button>
        <span
          className="font-mono text-xs font-semibold text-gray-900 select-all break-all"
          title={m.relativePath}
        >
          {m.relativePath}
        </span>
        <button
          type="button"
          onClick={() => onCopyPath(m.relativePath)}
          className="p-1 rounded text-gray-400 hover:text-indigo-700 hover:bg-indigo-50 shrink-0"
          title="Copy file path"
        >
          {isCopied ? (
            <Check className="h-3.5 w-3.5 text-green-600" />
          ) : (
            <Copy className="h-3.5 w-3.5" />
          )}
        </button>
        {m.lines.length > 0 && (
          <button
            type="button"
            onClick={() =>
              onOpenContext(m.relativePath, m.lines[m.lines.length - 1].lineNumber)
            }
            className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium text-indigo-700 bg-indigo-50 hover:bg-indigo-100 shrink-0"
            title={`View surrounding lines around L${m.lines[m.lines.length - 1].lineNumber}`}
          >
            <Eye className="h-3 w-3" />
            Context
          </button>
        )}
        {onOpenInNodeExplorer && (
          <button
            type="button"
            onClick={() =>
              onOpenInNodeExplorer(
                m.relativePath,
                m.lines.length > 0 ? m.lines[m.lines.length - 1].lineNumber : undefined
              )
            }
            className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-xs font-medium text-gray-700 bg-white border border-gray-300 hover:bg-gray-50 shrink-0"
            title="Open this file in Node Explorer (VS Code)"
          >
            <ExternalLink className="h-3 w-3" />
            Node Explorer
          </button>
        )}
      </div>
      <button
        type="button"
        onClick={() => onToggleExpand(m.relativePath)}
        className="flex items-center gap-2 shrink-0"
      >
        <span className="text-xs text-amber-800 bg-amber-100 px-2 py-0.5 rounded-full font-medium inline-flex items-center gap-1">
          <AlertTriangle className="h-3 w-3" />
          {m.totalMatches} match{m.totalMatches > 1 ? 'es' : ''} (last {m.lines.length})
        </span>
        <span className="text-xs text-gray-500">{isExpanded ? 'Collapse' : 'Expand'}</span>
      </button>
    </div>

    {isExpanded && (
      <div className="bg-gray-950 text-gray-100 font-mono text-xs p-3 overflow-x-auto space-y-1">
        {m.lines.map((line, i) => (
          <div key={i} className="group flex items-start gap-2 whitespace-pre-wrap break-all">
            <button
              type="button"
              onClick={() => onOpenContext(m.relativePath, line.lineNumber)}
              className="text-indigo-400 hover:text-indigo-200 hover:underline select-none shrink-0"
              title={`View surrounding context around line ${line.lineNumber}`}
            >
              L{line.lineNumber}
            </button>
            <span className="flex-1">{renderLogMatchText(line.text, query)}</span>
            {onOpenInNodeExplorer && (
              <button
                type="button"
                onClick={() => onOpenInNodeExplorer(m.relativePath, line.lineNumber)}
                className="opacity-0 group-hover:opacity-100 focus:opacity-100 text-gray-400 hover:text-indigo-300 shrink-0 transition-opacity"
                title={`Open line ${line.lineNumber} in Node Explorer`}
              >
                <ExternalLink className="h-3.5 w-3.5" />
              </button>
            )}
          </div>
        ))}
      </div>
    )}
  </div>
);

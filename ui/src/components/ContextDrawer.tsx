import React, { useEffect } from 'react';
import { X, Search } from 'lucide-react';

interface ContextDrawerProps {
  icon?: React.ReactNode;
  title: string;
  titleTooltip?: string;
  badge?: string;
  headerLeftExtra?: React.ReactNode;
  headerActions?: React.ReactNode;
  searchQuery?: string;
  onSearchQueryChange?: (value: string) => void;
  searchPlaceholder?: string;
  toolbarRight?: React.ReactNode;
  onClose: () => void;
  children: React.ReactNode;
}

export const ContextDrawer: React.FC<ContextDrawerProps> = ({
  icon,
  title,
  titleTooltip,
  badge,
  headerLeftExtra,
  headerActions,
  searchQuery,
  onSearchQueryChange,
  searchPlaceholder = 'Search & highlight...',
  toolbarRight,
  onClose,
  children,
}) => {
  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        onClose();
      }
    };
    window.addEventListener('keydown', handleKeyDown);
    return () => window.removeEventListener('keydown', handleKeyDown);
  }, [onClose]);

  return (
    <div className="fixed inset-0 z-50 flex justify-end bg-black/50" onClick={onClose}>
      <div
        className="w-full max-w-5xl bg-white h-full shadow-2xl flex flex-col"
        onClick={(e) => e.stopPropagation()}
      >
        {/* Header */}
        <div className="px-4 py-3 border-b border-gray-200 bg-gray-50 flex items-center justify-between gap-3">
          <div className="flex items-center gap-2 min-w-0">
            {icon}
            <span
              className="font-mono text-xs font-semibold text-gray-900 truncate select-all"
              title={titleTooltip || title}
            >
              {title}
            </span>
            {badge && (
              <span className="text-xs px-2 py-0.5 rounded bg-indigo-100 text-indigo-800 font-mono shrink-0">
                {badge}
              </span>
            )}
            {headerLeftExtra}
          </div>

          <div className="flex items-center gap-2 shrink-0">
            {headerActions}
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

        {/* Optional search/highlight toolbar */}
        {(onSearchQueryChange || toolbarRight) && (
          <div className="px-4 py-2 border-b border-gray-200 bg-white flex items-center justify-between gap-3 flex-wrap">
            {onSearchQueryChange ? (
              <div className="relative flex-1 min-w-[220px] max-w-md">
                <Search className="h-3.5 w-3.5 text-gray-400 absolute left-2.5 top-1/2 -translate-y-1/2" />
                <input
                  type="text"
                  value={searchQuery ?? ''}
                  onChange={(e) => onSearchQueryChange(e.target.value)}
                  placeholder={searchPlaceholder}
                  className="w-full pl-8 pr-3 py-1 text-xs font-mono border border-gray-300 rounded-md focus:border-indigo-500 focus:ring-indigo-500"
                />
              </div>
            ) : (
              <div />
            )}
            {toolbarRight}
          </div>
        )}

        {/* Body */}
        <div className="flex-1 overflow-auto bg-gray-950 text-gray-100 font-mono text-xs">
          {children}
        </div>
      </div>
    </div>
  );
};

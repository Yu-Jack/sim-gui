import React, { useState } from 'react';
import { ChevronDown, ChevronRight, FolderCheck, FolderX } from 'lucide-react';
import type { BundleContext } from '../../../api/client';

interface BundleNamespaceCoverageProps {
  bundleContext?: BundleContext;
}

export const BundleNamespaceCoverage: React.FC<BundleNamespaceCoverageProps> = ({ bundleContext }) => {
  const [expanded, setExpanded] = useState(true);

  if (!bundleContext || bundleContext.versionType === 'runtime') {
    return null;
  }

  const collected = bundleContext.collectedNamespaces ?? [];
  const uncollected = bundleContext.uncollectedNamespaces ?? [];
  if (collected.length === 0 && uncollected.length === 0) {
    return null;
  }

  const total = collected.length + uncollected.length;

  return (
    <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
      <button
        type="button"
        onClick={() => setExpanded(!expanded)}
        className="w-full px-4 py-3 bg-gray-50 border-b border-gray-200 flex items-center justify-between text-left hover:bg-gray-100/70 transition-colors"
      >
        <div className="flex items-center gap-2 flex-wrap">
          {expanded ? (
            <ChevronDown className="h-4 w-4 text-gray-500" />
          ) : (
            <ChevronRight className="h-4 w-4 text-gray-500" />
          )}
          <span className="text-sm font-semibold text-gray-900">
            Support Bundle Namespace Coverage
          </span>
          <span className="text-xs px-2 py-0.5 rounded-full bg-green-100 text-green-800 font-medium">
            {collected.length}{total > collected.length ? ` / ${total}` : ''} collected
          </span>
          {uncollected.length > 0 && (
            <span className="text-xs px-2 py-0.5 rounded-full bg-amber-100 text-amber-800 font-medium">
              {uncollected.length} not collected
            </span>
          )}
        </div>
        <span className="text-xs text-gray-500">
          {expanded ? 'Hide' : 'Show details'}
        </span>
      </button>

      {expanded && (
        <div className="p-4 space-y-4">
          {uncollected.length > 0 && (
            <div>
              <div className="flex items-center gap-1.5 text-xs font-semibold text-amber-800 mb-2">
                <FolderX className="h-3.5 w-3.5" />
                <span>Not Collected in Bundle ({uncollected.length}) — namespaced resources here are unavailable</span>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {uncollected.map((ns) => (
                  <span
                    key={ns}
                    className="px-2 py-0.5 rounded text-xs font-mono bg-amber-50 text-amber-900 border border-amber-200"
                  >
                    {ns}
                  </span>
                ))}
              </div>
            </div>
          )}

          <div>
            <div className="flex items-center gap-1.5 text-xs font-semibold text-green-800 mb-2">
              <FolderCheck className="h-3.5 w-3.5" />
              <span>Collected Namespaces ({collected.length})</span>
            </div>
            <div className="flex flex-wrap gap-1.5">
              {collected.map((ns) => (
                <span
                  key={ns}
                  className="px-2 py-0.5 rounded text-xs font-mono bg-green-50 text-green-900 border border-green-200"
                >
                  {ns}
                </span>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};

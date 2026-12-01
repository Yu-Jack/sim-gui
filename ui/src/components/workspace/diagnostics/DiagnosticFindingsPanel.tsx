import React, { useState } from 'react';
import { AlertTriangle, XCircle, Info } from 'lucide-react';
import type { DiagnosticFinding, DiagnosticSeverity, FindingCounts } from '../../../api/client';

interface DiagnosticFindingsPanelProps {
  findings: DiagnosticFinding[];
  counts: FindingCounts;
  showCategory?: boolean;
  emptyMessage?: string;
  renderActions?: (finding: DiagnosticFinding) => React.ReactNode;
}

const severityBadge = (sev: DiagnosticSeverity) => {
  switch (sev) {
    case 'critical':
      return 'bg-red-100 text-red-800 border-red-200';
    case 'warning':
      return 'bg-yellow-100 text-yellow-800 border-yellow-200';
    default:
      return 'bg-blue-100 text-blue-800 border-blue-200';
  }
};

const severityIcon = (sev: DiagnosticSeverity) => {
  switch (sev) {
    case 'critical':
      return <XCircle className="h-4 w-4 text-red-600 shrink-0 mt-0.5" />;
    case 'warning':
      return <AlertTriangle className="h-4 w-4 text-yellow-600 shrink-0 mt-0.5" />;
    default:
      return <Info className="h-4 w-4 text-blue-600 shrink-0 mt-0.5" />;
  }
};

export const DiagnosticFindingsPanel: React.FC<DiagnosticFindingsPanelProps> = ({
  findings,
  counts,
  showCategory = false,
  emptyMessage = 'No findings matching the selected severity.',
  renderActions,
}) => {
  const [severityFilter, setSeverityFilter] = useState<'all' | DiagnosticSeverity>('all');

  const safeFindings = findings || [];
  const filteredFindings = safeFindings.filter(
    (f) => severityFilter === 'all' || f.severity === severityFilter
  );

  return (
    <div className="bg-white rounded-lg shadow-sm border border-gray-200 overflow-hidden">
      <div className="px-4 py-3 bg-gray-50 border-b border-gray-200 flex flex-wrap items-center justify-between gap-2">
        <h4 className="text-sm font-semibold text-gray-900">
          Findings ({safeFindings.length})
        </h4>
        <div className="flex items-center gap-1.5 text-xs">
          {(['all', 'critical', 'warning', 'info'] as const).map((level) => {
            const count =
              level === 'all'
                ? safeFindings.length
                : level === 'critical'
                ? counts.critical
                : level === 'warning'
                ? counts.warning
                : counts.info;
            return (
              <button
                key={level}
                onClick={() => setSeverityFilter(level)}
                className={`px-2.5 py-1 rounded-full font-medium capitalize transition-colors ${
                  severityFilter === level
                    ? 'bg-indigo-600 text-white'
                    : 'bg-white text-gray-600 border border-gray-300 hover:bg-gray-100'
                }`}
              >
                {level} ({count})
              </button>
            );
          })}
        </div>
      </div>

      <div className="divide-y divide-gray-100">
        {filteredFindings.length === 0 ? (
          <div className="p-6 text-center text-sm text-gray-500">{emptyMessage}</div>
        ) : (
          filteredFindings.map((f, idx) => (
            <div key={idx} className="p-4 flex items-start gap-3">
              {severityIcon(f.severity)}
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className={`text-xs px-2 py-0.5 rounded border font-medium uppercase ${severityBadge(f.severity)}`}>
                    {f.severity}
                  </span>
                  {showCategory && (
                    <span className="text-xs px-2 py-0.5 rounded bg-gray-100 text-gray-700 font-mono">
                      {f.category}
                    </span>
                  )}
                  <span className="text-sm font-medium text-gray-900">{f.title}</span>
                  {f.resource && <span className="text-xs font-mono text-gray-500">{f.resource}</span>}
                </div>
                <p className="text-sm text-gray-700 mt-1 break-words">{f.message}</p>
                {f.suggestion && (
                  <p className="text-xs text-indigo-700 mt-1.5">Next step: {f.suggestion}</p>
                )}
                {renderActions?.(f)}
              </div>
            </div>
          ))
        )}
      </div>
    </div>
  );
};

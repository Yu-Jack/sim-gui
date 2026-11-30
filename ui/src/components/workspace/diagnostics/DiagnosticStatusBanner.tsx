import React from 'react';
import { CheckCircle2, AlertTriangle, XCircle } from 'lucide-react';
import type { HealthStatus } from '../../../api/client';

interface DiagnosticStatusBannerProps {
  status: HealthStatus;
  title: string;
  summary: string;
  badges?: React.ReactNode;
  subtitle?: React.ReactNode;
  rightContent?: React.ReactNode;
}

const statusBannerStyle = (status: HealthStatus) => {
  switch (status) {
    case 'critical':
      return 'bg-red-50 border-red-200 text-red-900';
    case 'degraded':
      return 'bg-yellow-50 border-yellow-200 text-yellow-900';
    case 'healthy':
      return 'bg-green-50 border-green-200 text-green-900';
    default:
      return 'bg-gray-50 border-gray-200 text-gray-900';
  }
};

export const DiagnosticStatusBanner: React.FC<DiagnosticStatusBannerProps> = ({
  status,
  title,
  summary,
  badges,
  subtitle,
  rightContent,
}) => {
  return (
    <div className={`rounded-lg border p-4 ${statusBannerStyle(status)}`}>
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="flex items-start gap-3">
          {status === 'healthy' ? (
            <CheckCircle2 className="h-6 w-6 text-green-600 shrink-0 mt-0.5" />
          ) : status === 'critical' ? (
            <XCircle className="h-6 w-6 text-red-600 shrink-0 mt-0.5" />
          ) : (
            <AlertTriangle className="h-6 w-6 text-yellow-600 shrink-0 mt-0.5" />
          )}
          <div>
            <div className="flex items-center gap-2 flex-wrap">
              <h3 className="text-base font-semibold tracking-wide">{title}</h3>
              {badges}
            </div>
            <p className="text-sm mt-1">{summary}</p>
            {subtitle && <div className="text-xs mt-1 opacity-80">{subtitle}</div>}
          </div>
        </div>
        {rightContent}
      </div>
    </div>
  );
};

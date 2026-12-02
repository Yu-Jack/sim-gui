import React from 'react';
import { FileText } from 'lucide-react';
import type { UpgradePlanInfo, UpgradeJobInfo } from '../../../api';

export const UpgradePlansTab: React.FC<{ plans: UpgradePlanInfo[] }> = ({ plans }) => {
  if (plans.length === 0) {
    return (
      <div className="p-4 text-center text-sm text-gray-500">
        No System Upgrade Controller plans found.
      </div>
    );
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2 text-left">Plan</th>
          <th className="px-4 py-2 text-left">Version</th>
          <th className="px-4 py-2 text-left">Applying Nodes</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {plans.map((p) => (
          <tr key={p.name}>
            <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{p.name}</td>
            <td className="px-4 py-2 font-mono text-xs text-gray-600">{p.version || '-'}</td>
            <td className="px-4 py-2 font-mono text-xs text-gray-700">
              {p.applying?.join(', ') || '-'}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

export const UpgradeJobsTab: React.FC<{ jobs: UpgradeJobInfo[] }> = ({ jobs }) => {
  if (jobs.length === 0) {
    return <div className="p-4 text-center text-sm text-gray-500">No upgrade jobs found.</div>;
  }

  return (
    <table className="min-w-full divide-y divide-gray-200 text-sm">
      <thead className="bg-gray-50 text-xs uppercase text-gray-500">
        <tr>
          <th className="px-4 py-2 text-left">Namespace</th>
          <th className="px-4 py-2 text-left">Job</th>
          <th className="px-4 py-2 text-left">Status</th>
          <th className="px-4 py-2 text-right">Succeeded / Failed / Active</th>
        </tr>
      </thead>
      <tbody className="divide-y divide-gray-100">
        {jobs.map((j) => (
          <tr key={`${j.namespace}/${j.name}`}>
            <td className="px-4 py-2 font-mono text-xs text-gray-600">{j.namespace}</td>
            <td className="px-4 py-2 font-mono text-xs font-medium text-gray-900">{j.name}</td>
            <td className="px-4 py-2 text-xs">
              <span
                className={`px-2 py-0.5 rounded font-medium ${
                  j.status === 'Failed'
                    ? 'bg-red-100 text-red-800'
                    : j.status === 'Succeeded'
                    ? 'bg-green-100 text-green-800'
                    : 'bg-blue-100 text-blue-800'
                }`}
              >
                {j.status}
              </span>
            </td>
            <td className="px-4 py-2 text-right font-mono text-xs">
              {j.succeeded} /{' '}
              <span className={j.failed > 0 ? 'text-red-600 font-semibold' : ''}>{j.failed}</span> /{' '}
              {j.active}
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  );
};

export const UpgradeLogsTab: React.FC<{ logFiles?: string[] }> = ({ logFiles }) => {
  if (!logFiles || logFiles.length === 0) {
    return (
      <div className="p-4 text-center text-sm text-gray-500">
        No upgrade log files found in extracted bundle (open Node Explorer first to extract bundle
        files if needed).
      </div>
    );
  }

  return (
    <ul className="divide-y divide-gray-100 text-xs font-mono">
      {logFiles.map((file) => (
        <li key={file} className="py-2 px-2 flex items-center gap-2 text-gray-800">
          <FileText className="h-3.5 w-3.5 text-gray-400 shrink-0" />
          <span>{file}</span>
        </li>
      ))}
    </ul>
  );
};

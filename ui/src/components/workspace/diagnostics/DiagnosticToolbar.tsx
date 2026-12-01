import React, { useState } from 'react';
import { RefreshCw, Loader2, Copy, Terminal } from 'lucide-react';
import type { Version } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';

interface DiagnosticToolbarProps {
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  onRun: () => void;
  runLabel: string;
  loading: boolean;
  fetchMarkdown: () => Promise<string>;
  apiUrl: string;
  markdownSuccessMessage: string;
  curlSuccessMessage: string;
  extraActions?: React.ReactNode;
}

export const DiagnosticToolbar: React.FC<DiagnosticToolbarProps> = ({
  versions,
  selectedVersion,
  onVersionChange,
  onRun,
  runLabel,
  loading,
  fetchMarkdown,
  apiUrl,
  markdownSuccessMessage,
  curlSuccessMessage,
  extraActions,
}) => {
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  const handleCopyMarkdown = async () => {
    if (!selectedVersion) return;
    setCopyingMd(true);
    try {
      const md = await fetchMarkdown();
      await navigator.clipboard.writeText(md);
      showSuccess(markdownSuccessMessage);
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion) return;
    await navigator.clipboard.writeText(`curl -s "${apiUrl}"`);
    showSuccess(curlSuccessMessage);
  };

  return (
    <div className="bg-white p-4 rounded-lg shadow-sm border border-gray-200 flex flex-wrap items-center justify-between gap-3">
      <div className="flex items-center gap-3">
        <label className="text-sm font-medium text-gray-700">Version:</label>
        <select
          value={selectedVersion}
          onChange={(e) => onVersionChange(e.target.value)}
          className="rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-1.5"
        >
          {versions.map((v) => (
            <option key={v.id} value={v.id}>
              {v.id} ({v.name})
            </option>
          ))}
        </select>
        <button
          onClick={onRun}
          disabled={loading || !selectedVersion}
          className="inline-flex items-center px-3 py-1.5 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50"
        >
          {loading ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <RefreshCw className="h-4 w-4 mr-1.5" />}
          {loading ? 'Scanning...' : runLabel}
        </button>
      </div>

      <div className="flex items-center gap-2 flex-wrap">
        {extraActions}
        <button
          onClick={handleCopyMarkdown}
          disabled={copyingMd || !selectedVersion}
          className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-sm font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
          title="Copy Markdown summary for GitHub issues or AI chat"
        >
          {copyingMd ? <Loader2 className="h-4 w-4 mr-1.5 animate-spin" /> : <Copy className="h-4 w-4 mr-1.5" />}
          Copy Markdown
        </button>
        <button
          onClick={handleCopyCurl}
          disabled={!selectedVersion}
          className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-sm font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
          title="Copy API cURL command for Skills / CLI"
        >
          <Terminal className="h-4 w-4 mr-1.5" />
          Copy API cURL
        </button>
      </div>
    </div>
  );
};

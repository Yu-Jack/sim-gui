import React, { useState, useEffect, useCallback, useRef } from 'react';
import { ExternalLink, Copy, Check, FileText, Loader2 } from 'lucide-react';
import { startCodeServer, openCodeServerFile } from '../../api';
import { useToast } from '../../contexts/ToastContext';
import type { NodeExplorerSelection } from '../../types';

interface NodeExplorerProps {
  workspaceName: string;
  versions: { id: string; name: string }[];
  initialSelection?: NodeExplorerSelection;
}

const NodeExplorer: React.FC<NodeExplorerProps> = ({
  workspaceName,
  versions,
  initialSelection,
}) => {
  const targetVersion = initialSelection?.version;
  const targetFile = initialSelection?.file;
  const targetLine = initialSelection?.line;
  const targetQuery = initialSelection?.query;

  const [selectedVersion, setSelectedVersion] = useState<string>('');
  const effectiveVersion =
    selectedVersion || targetVersion || (versions.length > 0 ? versions[versions.length - 1].id : '');
  const [codeServerUrl, setCodeServerUrl] = useState<string>('');
  const [loading, setLoading] = useState<boolean>(false);
  const [error, setError] = useState<string>('');
  const [reloadNonce, setReloadNonce] = useState<number>(0);
  const [openingFile, setOpeningFile] = useState<boolean>(false);
  const [copiedQuery, setCopiedQuery] = useState<boolean>(false);
  const autoOpenedKeyRef = useRef<string>('');
  const { showSuccess, showError } = useToast();

  const handleReload = useCallback(() => {
    autoOpenedKeyRef.current = '';
    setReloadNonce((n) => n + 1);
  }, []);

  const handleOpenTargetFile = useCallback(
    async (silent = false) => {
      if (!effectiveVersion || !targetFile) return;
      setOpeningFile(true);
      try {
        await openCodeServerFile(workspaceName, effectiveVersion, targetFile, targetLine);
        if (!silent) {
          showSuccess(
            `Requested ${targetFile}${targetLine ? `:${targetLine}` : ''} in a shared VS Code window`
          );
        }
      } catch (err: unknown) {
        if (!silent) {
          showError(err instanceof Error ? err.message : 'Failed to open file in VS Code');
        }
      } finally {
        setOpeningFile(false);
      }
    },
    [workspaceName, effectiveVersion, targetFile, targetLine, showSuccess, showError]
  );

  const handleIframeLoad = useCallback(() => {
    if (!targetFile || !effectiveVersion) return;
    const key = `${effectiveVersion}|${targetFile}|${targetLine || 0}|${reloadNonce}`;
    if (autoOpenedKeyRef.current === key) return;
    autoOpenedKeyRef.current = key;
    // Give VS Code Web a brief moment to establish its IPC socket before sending --goto.
    setTimeout(() => {
      handleOpenTargetFile(true);
    }, 1500);
  }, [effectiveVersion, targetFile, targetLine, reloadNonce, handleOpenTargetFile]);

  const handleCopyQuery = async () => {
    if (!targetQuery) return;
    try {
      await navigator.clipboard.writeText(targetQuery);
      setCopiedQuery(true);
      showSuccess('Copied search keyword — press Cmd/Ctrl+F in VS Code and paste');
      setTimeout(() => setCopiedQuery(false), 1500);
    } catch {
      showError('Failed to copy search keyword');
    }
  };

  useEffect(() => {
    if (!effectiveVersion) return;
    let cancelled = false;

    const load = async () => {
      setLoading(true);
      setError('');
      setCodeServerUrl('');
      try {
        const data = await startCodeServer(workspaceName, effectiveVersion);
        if (!cancelled) {
          setCodeServerUrl(data.url);
        }
      } catch (err: unknown) {
        if (!cancelled) {
          console.error('Failed to start code-server:', err);
          setError(err instanceof Error ? err.message : 'Failed to start code-server');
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
  }, [workspaceName, effectiveVersion, reloadNonce]);

  return (
    <div className="h-full flex flex-col">
      <div className="p-4 border-b flex items-center gap-4 bg-white">
        <select
          value={effectiveVersion}
          onChange={(e) => setSelectedVersion(e.target.value)}
          className="border rounded px-2 py-1"
        >
          {versions.map((v) => (
            <option key={v.id} value={v.id}>
              {v.name} ({v.id})
            </option>
          ))}
        </select>
        <button
          onClick={handleReload}
          className="px-3 py-1 bg-blue-500 text-white rounded hover:bg-blue-600"
        >
          Reload Editor
        </button>
        {codeServerUrl && (
          <a
            href={codeServerUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="text-blue-500 hover:underline ml-auto"
          >
            Open in New Tab
          </a>
        )}
      </div>

      <p className="px-4 py-2 border-b bg-amber-50 text-xs text-amber-800">
        The editor is shared: users can access other folders, and opening a file may use another active editor window.
      </p>

      {initialSelection?.file && (
        <div className="px-4 py-2 border-b bg-indigo-50/80 flex items-center justify-between gap-3 flex-wrap text-xs">
          <div className="flex items-center gap-2 min-w-0">
            <FileText className="h-3.5 w-3.5 text-indigo-600 shrink-0" />
            <span className="text-gray-600 shrink-0">Target:</span>
            <span
              className="font-mono font-semibold text-gray-900 truncate select-all"
              title={initialSelection.file}
            >
              {initialSelection.file}
              {initialSelection.line ? `:${initialSelection.line}` : ''}
            </span>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              onClick={() => handleOpenTargetFile(false)}
              disabled={openingFile || loading || !codeServerUrl}
              className="inline-flex items-center px-2.5 py-1 rounded bg-indigo-600 text-white hover:bg-indigo-700 disabled:opacity-50 font-medium"
            >
              {openingFile ? (
                <Loader2 className="h-3.5 w-3.5 mr-1 animate-spin" />
              ) : (
                <ExternalLink className="h-3.5 w-3.5 mr-1" />
              )}
              Jump to File{initialSelection.line ? `:L${initialSelection.line}` : ''}
            </button>
            {initialSelection.query && (
              <button
                type="button"
                onClick={handleCopyQuery}
                className="inline-flex items-center px-2.5 py-1 rounded border border-indigo-300 bg-white text-indigo-700 hover:bg-indigo-50 font-medium"
                title={`Copy "${initialSelection.query}" for Ctrl/Cmd+F in VS Code`}
              >
                {copiedQuery ? (
                  <Check className="h-3.5 w-3.5 mr-1 text-green-600" />
                ) : (
                  <Copy className="h-3.5 w-3.5 mr-1" />
                )}
                Copy Search Term
              </button>
            )}
          </div>
        </div>
      )}

      <div className="flex-1 relative bg-gray-100">
        {loading && (
          <div className="absolute inset-0 flex items-center justify-center">
            <div className="text-lg text-gray-600">Starting VS Code Server...</div>
          </div>
        )}

        {error && (
          <div className="absolute inset-0 flex items-center justify-center">
            <div className="text-red-500">Error: {error}</div>
          </div>
        )}

        {codeServerUrl && !loading && (
          <iframe
            src={codeServerUrl}
            onLoad={handleIframeLoad}
            className="w-full h-full border-0"
            title="VS Code Server"
            allow="clipboard-read; clipboard-write"
          />
        )}
      </div>
    </div>
  );
};

export default NodeExplorer;

import React, { useEffect, useState, useCallback, useRef } from 'react';
import { Link, useParams, useSearchParams } from 'react-router-dom';
import { ArrowLeft, Eye, Pencil, Trash2, Loader2, Download, Copy, ChevronDown, Share2 } from 'lucide-react';
import { getWorkspace, getSimulatorStatus, renameWorkspace, cleanAllWorkspaceImages, getWorkspaceKubeconfigUrl, getApiOrigin, getServerCapabilities } from '../../api';
import type { ServerCapabilities } from '../../api';
import type {
  Workspace,
  WorkspaceTab,
  DiagnosticModule,
  ResourceHistorySelection,
  NodeExplorerSelection,
  SimulatorStatus,
} from '../../types';
import { UploadArea } from './UploadArea';
import { WorkspaceSidebar } from './WorkspaceSidebar';
import { getWorkspaceDisplayName, getWorkspaceEditableName } from '../../utils/workspace';
import { buildKubeconfigCurlCommand } from '../../utils/kubeconfig';
import { VersionList } from './VersionList';
import { ResourceHistory } from '../resource-history';
import NodeExplorer from '../node-explorer';
import { Diagnostics } from '../diagnostics';
import { useToast } from '../../contexts/ToastContext';
import { ConfirmDialog } from '../../components/ConfirmDialog';
import { ShareWorkspaceDialog } from './ShareWorkspaceDialog';

const VALID_TABS = new Set<WorkspaceTab>(['upload', 'versions', 'search', 'explorer', 'diagnostics']);

const VALID_MODULES = new Set<DiagnosticModule>([
  'overview',
  'upgrade',
  'drain',
  'vm',
  'migration',
  'storage',
  'network',
  'logs',
]);

export const WorkspaceDetail: React.FC = () => {
  const { name, user, owner } = useParams<{ name: string; user: string; owner: string }>();
  const readOnly = Boolean(user || owner);
  const [searchParams, setSearchParams] = useSearchParams();
  const [workspace, setWorkspace] = useState<Workspace | null>(null);
  const [workspaceError, setWorkspaceError] = useState<string | null>(null);
  const workspaceRequest = useRef(0);
  const [statuses, setStatuses] = useState<Record<string, SimulatorStatus>>({});
  const statusRequest = useRef(0);
  const statusApplied = useRef(0);
  const [capabilities, setCapabilities] = useState<ServerCapabilities | null>(null);

  const rawTab = searchParams.get('tab') as WorkspaceTab | null;
  const activeTab: WorkspaceTab = rawTab && VALID_TABS.has(rawTab) &&
    (!readOnly || rawTab !== 'upload' && rawTab !== 'explorer') ? rawTab : 'versions';

  const rawModule = searchParams.get('module') as DiagnosticModule | null;
  const activeModule: DiagnosticModule = rawModule && VALID_MODULES.has(rawModule) ? rawModule : 'overview';

  const handleNavigate = (tab: WorkspaceTab, module?: DiagnosticModule) => {
    if (tab === 'diagnostics') {
      const targetModule: DiagnosticModule = module ?? 'overview';
      if (activeTab === 'diagnostics' && activeModule === targetModule) return;
      const next = new URLSearchParams();
      next.set('tab', 'diagnostics');
      next.set('module', targetModule);
      const currentVersion = searchParams.get('version');
      if (currentVersion) {
        next.set('version', currentVersion);
      }
      setSearchParams(next);
      return;
    }

    if (tab === activeTab) return;
    const next = new URLSearchParams();
    next.set('tab', tab);
    setSearchParams(next);
  };

  const resourceHistorySelection: ResourceHistorySelection | undefined =
    activeTab === 'search' && searchParams.get('type') && searchParams.get('name')
      ? {
          namespace: searchParams.get('ns') || 'default',
          resourceType: searchParams.get('type') || '',
          resourceName: searchParams.get('name') || '',
        }
      : undefined;

  const nodeExplorerLineParam = Number(searchParams.get('line') || '0');
  const nodeExplorerSelection: NodeExplorerSelection | undefined =
    activeTab === 'explorer' && (searchParams.get('version') || searchParams.get('file'))
      ? {
          version: searchParams.get('version') || undefined,
          file: searchParams.get('file') || undefined,
          line: Number.isFinite(nodeExplorerLineParam) && nodeExplorerLineParam > 0 ? nodeExplorerLineParam : undefined,
          query: searchParams.get('q') || undefined,
        }
      : undefined;

  const [isRenaming, setIsRenaming] = useState(false);
  const [renameValue, setRenameValue] = useState('');
  const [showRenameModal, setShowRenameModal] = useState(false);
  const [showCopyMenu, setShowCopyMenu] = useState(false);
  const [isCleaning, setIsCleaning] = useState(false);
  const [showShareDialog, setShowShareDialog] = useState(false);
  const copyMenuRef = useRef<HTMLDivElement>(null);
  const { showSuccess, showError } = useToast();
  useEffect(() => {
    let active = true;
    getServerCapabilities().then((value) => {
      if (active) setCapabilities(value);
    }).catch((error) => {
      console.error('Failed to load server capabilities', error);
      if (active) showError('Failed to load server capabilities; kubeconfig export is unavailable.');
    });
    return () => { active = false; };
  }, [showError]);
  const [confirmDialog, setConfirmDialog] = useState<{
    isOpen: boolean;
    title: string;
    message: string;
    onConfirm: () => void;
    variant?: 'danger' | 'warning';
  }>({
    isOpen: false,
    title: '',
    message: '',
    onConfirm: () => {},
  });

  const loadWorkspace = useCallback(async () => {
    if (!name) return;
    const request = ++workspaceRequest.current;
    try {
      const data = await getWorkspace(name);
      if (request === workspaceRequest.current) {
        setWorkspace(data);
        setWorkspaceError(null);
      }
    } catch (error) {
      console.error('Failed to load workspace', error);
      if (request === workspaceRequest.current) setWorkspaceError(name);
    }
  }, [name]);

  const loadStatuses = useCallback(async () => {
    if (!name || !workspace || workspace.name !== name) return;
    const request = ++statusRequest.current;
    const newStatuses: Record<string, SimulatorStatus> = {};
    for (const version of workspace.versions) {
      try {
        const status = await getSimulatorStatus(name, version.id);
        newStatuses[version.id] = status;
      } catch (error) {
        console.error(`Failed to load status for ${version.id}`, error);
      }
    }
    if (request > statusApplied.current) {
      statusApplied.current = request;
      setStatuses(newStatuses);
    }
  }, [name, workspace]);

  useEffect(() => {
    const requestCounter = workspaceRequest;
    const init = async () => {
      await loadWorkspace();
    };
    init();
    return () => { requestCounter.current++; };
  }, [loadWorkspace]);

  useEffect(() => {
    const requestCounter = statusRequest;
    const appliedCounter = statusApplied;
    if (workspace && workspace.name === name) {
      const initStatus = async () => {
        await loadStatuses();
      };
      initStatus();
      const interval = setInterval(loadStatuses, 5000); // Poll every 5 seconds
      return () => {
        clearInterval(interval);
        appliedCounter.current = ++requestCounter.current;
      };
    }
  }, [workspace, name, loadStatuses]);

  const handleCleanAll = async () => {
    if (!name) return;
    setConfirmDialog({
      isOpen: true,
      title: 'Clean All Images',
      message: 'Are you sure you want to stop all simulators and clean all Docker images for this workspace? This will free up disk space but you\'ll need to restart simulators after.',
      variant: 'warning',
      onConfirm: async () => {
        setConfirmDialog({ ...confirmDialog, isOpen: false });
        setIsCleaning(true);
        try {
          await cleanAllWorkspaceImages(name);
          showSuccess('All containers and images cleaned successfully!');
          await loadWorkspace();
          await loadStatuses();
        } catch (error) {
          console.error('Failed to clean all images', error);
          showError('Failed to clean all images');
        } finally {
          setIsCleaning(false);
        }
      },
    });
  };

  const handleRenameSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!workspace || !name || !renameValue.trim() || renameValue === getWorkspaceEditableName(workspace)) return;
    
    setIsRenaming(true);
    try {
      await renameWorkspace(name, renameValue);
      setShowRenameModal(false);
      await loadWorkspace();
    } catch (err) {
        console.error(err);
        showError('Failed to rename workspace');
    } finally {
        setIsRenaming(false);
    }
  };

  const handleCopyK9sCommand = () => {
    if (!name) return;
    const kubeconfigPath = `/tmp/sim-${name}.kubeconfig`;
    const command = `${buildKubeconfigCurlCommand(getApiOrigin(), getWorkspaceKubeconfigUrl(name), kubeconfigPath)} && k9s --kubeconfig ${kubeconfigPath}`;
    navigator.clipboard.writeText(command);
    showSuccess('Copied k9s command to clipboard!');
    setShowCopyMenu(false);
  };

  const handleCopyExportCommand = () => {
    if (!name) return;
    const kubeconfigPath = `/tmp/sim-${name}.kubeconfig`;
    const command = `${buildKubeconfigCurlCommand(getApiOrigin(), getWorkspaceKubeconfigUrl(name), kubeconfigPath)} && export KUBECONFIG=${kubeconfigPath}`;
    navigator.clipboard.writeText(command);
    showSuccess('Copied export command to clipboard!');
    setShowCopyMenu(false);
  };

  // Close dropdown when clicking outside
  useEffect(() => {
    const handleClickOutside = (event: MouseEvent) => {
      if (copyMenuRef.current && !copyMenuRef.current.contains(event.target as Node)) {
        setShowCopyMenu(false);
      }
    };
    document.addEventListener('mousedown', handleClickOutside);
    return () => document.removeEventListener('mousedown', handleClickOutside);
  }, []);

  if (workspaceError === name) return <div role="alert" className="p-6 text-red-700">Failed to load workspace. Please refresh to retry.</div>;
  if (!workspace || !name || workspace.name !== name) return <div className="p-6 text-gray-500">Loading...</div>;

  const simulatorVersions = workspace.versions.filter((version) => version.type !== 'runtime');
  const runningCount = simulatorVersions.some((version) => !statuses[version.id])
    ? null
    : simulatorVersions.filter((version) => statuses[version.id].running).length;

  return (
    <>
      <ConfirmDialog
        isOpen={confirmDialog.isOpen}
        title={confirmDialog.title}
        message={confirmDialog.message}
        onConfirm={confirmDialog.onConfirm}
        onCancel={() => setConfirmDialog({ ...confirmDialog, isOpen: false })}
        variant={confirmDialog.variant}
      />

      {showShareDialog && <ShareWorkspaceDialog workspace={name} onClose={() => setShowShareDialog(false)} />}

      {showRenameModal && (
        <div className="fixed inset-0 bg-gray-500 bg-opacity-75 flex items-center justify-center z-50">
          <div className="bg-white rounded-lg p-6 max-w-md w-full">
            <h3 className="text-lg font-medium text-gray-900 mb-4">Rename Workspace</h3>
            <form onSubmit={handleRenameSubmit}>
              <input
                type="text"
                value={renameValue}
                onChange={(e) => setRenameValue(e.target.value)}
                className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border p-2 mb-4"
                autoFocus
                disabled={isRenaming}
              />
              <div className="flex justify-end gap-3">
                <button
                  type="button"
                  onClick={() => setShowRenameModal(false)}
                  disabled={isRenaming}
                  className="px-4 py-2 border border-gray-300 text-sm font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={isRenaming}
                  className="px-4 py-2 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700"
                >
                  {isRenaming ? 'Renaming...' : 'Rename'}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      <div className="flex flex-col lg:flex-row flex-1 min-w-0">
        <WorkspaceSidebar
          activeTab={activeTab}
          activeModule={activeModule}
          versionCount={workspace.versions.length}
          runningCount={runningCount}
          readOnly={readOnly}
          onSelect={handleNavigate}
        />
        <div className="flex-1 min-w-0 w-full">
          <div className="max-w-[1600px] mx-auto px-4 sm:px-6 lg:px-8 pt-6 pb-14 space-y-6">
            {readOnly && (
              <div className="flex flex-wrap items-center justify-between gap-3 rounded-md border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-950">
                <div className="flex items-center gap-2">
                  <Eye className="h-4 w-4 flex-shrink-0" />
                  <span>
                    <strong>{user ? 'Admin' : 'Shared'} read-only view</strong>
                    {' · '}Viewing {user || owner}'s workspace. Changes and kubeconfig exports are disabled.
                  </span>
                </div>
                <Link to={user ? '/admin' : '/'} className="inline-flex items-center gap-1 font-medium text-amber-900 underline-offset-2 hover:underline">
                  <ArrowLeft className="h-4 w-4" />
                  {user ? 'Administration' : 'Workspaces'}
                </Link>
              </div>
            )}
            <div className="flex flex-wrap justify-between items-center gap-4">
              <div className="flex items-center gap-3">
                <h1 className="text-2xl font-semibold text-gray-900">
                  Workspace: {getWorkspaceDisplayName(workspace)}
                </h1>
                {!readOnly && <button
                  onClick={() => {
                    setRenameValue(getWorkspaceEditableName(workspace));
                    setShowRenameModal(true);
                  }}
                  className="p-1 text-gray-400 hover:text-indigo-600 transition-colors"
                >
                  <Pencil className="h-5 w-5" />
                </button>}
              </div>
              {!readOnly && <div className="flex gap-3">
                {capabilities?.authMode === 'oauth' && (
                  <button type="button" onClick={() => setShowShareDialog(true)}
                    className="inline-flex items-center px-4 py-2 border border-slate-300 text-sm font-medium rounded-md text-slate-700 bg-white hover:bg-slate-50">
                    <Share2 className="h-4 w-4 mr-2" />
                    Share
                  </button>
                )}
                <div className="relative" ref={copyMenuRef}>
                  <button
                    onClick={() => setShowCopyMenu(!showCopyMenu)}
                    disabled={!capabilities}
                    className="inline-flex items-center px-4 py-2 border border-gray-300 text-sm font-medium rounded-md text-green-700 bg-green-100 hover:bg-green-200"
                    title="Export Workspace kubeconfig"
                  >
                    <Download className="h-4 w-4 mr-2" />
                    Export Workspace Kubeconfig
                    <ChevronDown className="h-4 w-4 ml-2" />
                  </button>
                  {showCopyMenu && (
                    <div className="absolute right-0 mt-2 w-56 rounded-md shadow-lg bg-white ring-1 ring-black ring-opacity-5 z-50">
                      <div className="py-1" role="menu">
                        {capabilities?.simulatorTLSInsecure && (
                          <p className="px-4 py-2 text-xs text-amber-700">
                            Simulator kubeconfigs skip server certificate verification; client certificate authentication remains enabled.
                          </p>
                        )}
                        {capabilities?.copyKubeconfigCommands && getApiOrigin().startsWith('https://') && (
                          <p className="px-4 py-2 text-xs text-amber-700">
                            Copied commands use -k to skip TLS certificate verification.
                          </p>
                        )}
                        {capabilities?.copyKubeconfigCommands && <button
                          onClick={handleCopyK9sCommand}
                          className="w-full text-left px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 flex items-center"
                          role="menuitem"
                        >
                          <Copy className="h-4 w-4 mr-2" />
                          k9s Command
                        </button>}
                        {capabilities?.copyKubeconfigCommands && <button
                          onClick={handleCopyExportCommand}
                          className="w-full text-left px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 flex items-center"
                          role="menuitem"
                        >
                          <Copy className="h-4 w-4 mr-2" />
                          Export Command
                        </button>}
                        <a
                          href={getWorkspaceKubeconfigUrl(name)}
                          download={`${name}-all.kubeconfig`}
                          className="w-full text-left px-4 py-2 text-sm text-gray-700 hover:bg-gray-100 flex items-center"
                          role="menuitem"
                          onClick={() => setShowCopyMenu(false)}
                        >
                          <Download className="h-4 w-4 mr-2" />
                          Download Workspace Kubeconfig
                        </a>
                      </div>
                    </div>
                  )}
                </div>
                <button
                  onClick={handleCleanAll}
                  disabled={isCleaning}
                  className="inline-flex items-center px-4 py-2 border border-transparent text-sm font-medium rounded-md text-white bg-orange-600 hover:bg-orange-700 disabled:opacity-50 disabled:cursor-not-allowed"
                  title="Stop all simulators and clean all Docker images"
                >
                  {isCleaning ? <Loader2 className="h-4 w-4 mr-2 animate-spin" /> : <Trash2 className="h-4 w-4 mr-2" />}
                  {isCleaning ? 'Cleaning...' : 'Clean All Images'}
                </button>
              </div>}
            </div>

            {!readOnly && activeTab === 'upload' && (
              <UploadArea key={name} workspaceName={name} onUploadComplete={() => {
                loadWorkspace();
                handleNavigate('versions');
              }} />
            )}

            {activeTab === 'versions' && (
              <VersionList
                workspace={workspace}
                statuses={statuses}
                capabilities={capabilities}
                readOnly={readOnly}
                onRefresh={async () => {
                  await loadStatuses();
                  await loadWorkspace();
                }}
              />
            )}

            {activeTab === 'search' && (
              <ResourceHistory
                workspaceName={name}
                initialSelection={resourceHistorySelection}
                onSearchSync={(selection) => {
                  const next = new URLSearchParams(searchParams);
                  next.set('tab', 'search');
                  next.set('ns', selection.namespace);
                  next.set('type', selection.resourceType);
                  next.set('name', selection.resourceName);
                  setSearchParams(next, { replace: true });
                }}
                onOpenVM={(selection) => {
                  const next = new URLSearchParams();
                  next.set('tab', 'diagnostics');
                  next.set('module', 'vm');
                  next.set('ns', selection.namespace);
                  next.set('vm', selection.vmName);
                  setSearchParams(next);
                }}
              />
            )}

            {activeTab === 'explorer' && (
              <div className="h-[calc(100vh-170px)]">
                <NodeExplorer
                  workspaceName={name}
                  versions={workspace.versions}
                  initialSelection={nodeExplorerSelection}
                />
              </div>
            )}

            {activeTab === 'diagnostics' && (
              <Diagnostics
                workspaceName={name}
                versions={workspace.versions}
                onOpenResourceHistory={(selection) => {
                  const next = new URLSearchParams();
                  next.set('tab', 'search');
                  next.set('ns', selection.namespace);
                  next.set('type', selection.resourceType);
                  next.set('name', selection.resourceName);
                  setSearchParams(next);
                }}
                onOpenInNodeExplorer={(selection) => {
                  const next = new URLSearchParams();
                  next.set('tab', 'explorer');
                  if (selection.version) next.set('version', selection.version);
                  if (selection.file) next.set('file', selection.file);
                  if (selection.line) next.set('line', String(selection.line));
                  if (selection.query) next.set('q', selection.query);
                  setSearchParams(next);
                }}
              />
            )}
          </div>
        </div>
      </div>
    </>
  );
};


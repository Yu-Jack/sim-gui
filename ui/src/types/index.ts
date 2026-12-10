export interface Version {
  id: string;
  name: string;
  type?: 'support-bundle' | 'runtime';
  createdAt: string;
  path: string;
  supportBundleName: string;
}

export interface Workspace {
  name: string;
  displayName?: string;
  createdAt: string;
  versions: Version[];
}

export interface SimulatorStatus {
  running: boolean;
  ready: boolean;
  active: boolean;
  phase: 'stopped' | 'starting' | 'initializing' | 'ready' | 'failed' | 'unknown';
  slowStartup: boolean;
}

export interface UpdateStatus {
  updateAvailable: boolean;
  currentCommit: string;
  latestCommit: string;
  lastChecked: string;
  message: string;
}

export interface ResourceHistorySelection {
  namespace: string;
  resourceType: string;
  resourceName: string;
}

export interface NodeExplorerSelection {
  version?: string;
  file?: string;
  line?: number;
  query?: string;
}

export interface VMSelection {
  namespace: string;
  vmName: string;
}

export interface LogScanSelection {
  query: string;
  scope?: 'nodes' | 'pods' | 'all';
  node?: string;
}

export type WorkspaceTab = 'upload' | 'versions' | 'search' | 'explorer' | 'diagnostics';

export type DiagnosticModule =
  | 'overview'
  | 'upgrade'
  | 'drain'
  | 'vm'
  | 'migration'
  | 'storage'
  | 'network'
  | 'logs';



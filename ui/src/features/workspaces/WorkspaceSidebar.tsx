import React, { useState } from 'react';
import {
  Activity,
  ArrowUpCircle,
  ChevronDown,
  ChevronUp,
  FileSearch,
  Folder,
  GitBranch,
  HardDrive,
  List,
  Monitor,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Search,
  ShieldAlert,
  Upload,
} from 'lucide-react';
import type { DiagnosticModule, WorkspaceTab } from '../../types';

interface NavItem {
  id: string;
  label: string;
  icon: React.ElementType;
  tab: WorkspaceTab;
  module?: DiagnosticModule;
  badge?: string;
  badgeActive?: boolean;
}

interface NavGroup {
  id: string;
  label: string;
  items: NavItem[];
}

interface WorkspaceSidebarProps {
  activeTab: WorkspaceTab;
  activeModule: DiagnosticModule;
  versionCount: number;
  runningCount: number | null;
  readOnly?: boolean;
  onSelect: (tab: WorkspaceTab, module?: DiagnosticModule) => void;
}

const COLLAPSED_STORAGE_KEY = 'sim-gui:workspace-sidebar-collapsed';

function readInitialCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSED_STORAGE_KEY) === 'true';
  } catch {
    return false;
  }
}

export const WorkspaceSidebar: React.FC<WorkspaceSidebarProps> = ({
  activeTab,
  activeModule,
  versionCount,
  runningCount,
  readOnly = false,
  onSelect,
}) => {
  const [collapsed, setCollapsed] = useState<boolean>(readInitialCollapsed);
  const [mobileOpen, setMobileOpen] = useState(false);

  const toggleCollapsed = () => {
    setCollapsed((prev) => {
      const next = !prev;
      try {
        localStorage.setItem(COLLAPSED_STORAGE_KEY, String(next));
      } catch {
        // Ignore storage errors (e.g. private browsing)
      }
      return next;
    });
  };

  const versionBadge =
    versionCount > 0
      ? runningCount === null
        ? '?'
        : runningCount > 0
        ? `${runningCount}/${versionCount}`
        : String(versionCount)
      : undefined;

  const groups: NavGroup[] = [
    {
      id: 'workspace',
      label: 'Workspace',
      items: [
        {
          id: 'versions',
          label: 'Versions',
          icon: List,
          tab: 'versions',
          badge: versionBadge,
          badgeActive: runningCount !== null && runningCount > 0,
        },
        {
          id: 'upload',
          label: 'Upload Bundle',
          icon: Upload,
          tab: 'upload',
        },
      ],
    },
    {
      id: 'diagnostics',
      label: 'Diagnostics',
      items: [
        { id: 'diag-overview', label: 'Cluster Overview', icon: Activity, tab: 'diagnostics', module: 'overview' },
        { id: 'diag-upgrade', label: 'Upgrade', icon: ArrowUpCircle, tab: 'diagnostics', module: 'upgrade' },
        { id: 'diag-drain', label: 'Drain Blockers', icon: ShieldAlert, tab: 'diagnostics', module: 'drain' },
        { id: 'diag-vm', label: 'VM Inspector', icon: Monitor, tab: 'diagnostics', module: 'vm' },
        { id: 'diag-migration', label: 'Live Migration', icon: GitBranch, tab: 'diagnostics', module: 'migration' },
        { id: 'diag-storage', label: 'Storage / Longhorn', icon: HardDrive, tab: 'diagnostics', module: 'storage' },
        { id: 'diag-network', label: 'Network / VLAN', icon: Network, tab: 'diagnostics', module: 'network' },
      ],
    },
    {
      id: 'tools',
      label: 'Tools',
      items: [
        { id: 'diag-logs', label: 'Log Scanner', icon: FileSearch, tab: 'diagnostics', module: 'logs' },
        { id: 'search', label: 'Resource Search', icon: Search, tab: 'search' },
        { id: 'explorer', label: 'Node Explorer', icon: Folder, tab: 'explorer' },
      ],
    },
  ];

  const visibleGroups = readOnly
    ? groups.map((group) => ({
        ...group,
        items: group.items.filter((item) => item.id !== 'upload' && item.id !== 'explorer'),
      }))
    : groups;

  const isItemActive = (item: NavItem): boolean => {
    if (item.tab !== activeTab) return false;
    if (item.tab === 'diagnostics') {
      return item.module === activeModule;
    }
    return true;
  };

  const activeItem = visibleGroups.flatMap((g) => g.items).find(isItemActive) ?? visibleGroups[0].items[0];
  const ActiveIcon = activeItem.icon;

  const handleItemClick = (item: NavItem) => {
    onSelect(item.tab, item.module);
    setMobileOpen(false);
  };

  return (
    <>
      {/* Mobile / tablet compact switcher */}
      <div className="lg:hidden w-full bg-white border-b border-gray-200 overflow-hidden">
        <button
          type="button"
          onClick={() => setMobileOpen((prev) => !prev)}
          className="w-full flex items-center justify-between px-4 py-2.5 text-sm font-medium text-gray-800 hover:bg-gray-50"
          aria-expanded={mobileOpen}
        >
          <span className="flex items-center gap-2">
            <ActiveIcon className="h-4 w-4 text-indigo-600" />
            <span>{activeItem.label}</span>
          </span>
          {mobileOpen ? (
            <ChevronUp className="h-4 w-4 text-gray-500" />
          ) : (
            <ChevronDown className="h-4 w-4 text-gray-500" />
          )}
        </button>

        {mobileOpen && (
          <nav className="border-t border-gray-200 px-3 py-3 space-y-4" aria-label="Workspace Navigation">
            {visibleGroups.map((group) => (
              <div key={group.id}>
                <div className="px-2 mb-1.5 text-[11px] font-semibold uppercase tracking-wider text-gray-400">
                  {group.label}
                </div>
                <div className="grid grid-cols-2 sm:grid-cols-3 gap-1.5">
                  {group.items.map((item) => {
                    const Icon = item.icon;
                    const active = isItemActive(item);
                    return (
                      <button
                        key={item.id}
                        type="button"
                        onClick={() => handleItemClick(item)}
                        className={`flex items-center gap-2 px-2.5 py-2 rounded-md text-sm font-medium transition-colors text-left ${
                          active
                            ? 'bg-indigo-50 text-indigo-700 ring-1 ring-inset ring-indigo-200'
                            : 'text-gray-700 hover:bg-gray-100'
                        }`}
                      >
                        <Icon className={`h-4 w-4 flex-shrink-0 ${active ? 'text-indigo-600' : 'text-gray-400'}`} />
                        <span className="truncate">{item.label}</span>
                      </button>
                    );
                  })}
                </div>
              </div>
            ))}
          </nav>
        )}
      </div>

      {/* Desktop full-height flush-left collapsible sidebar */}
      <aside
        className={`hidden lg:flex flex-col flex-shrink-0 sticky top-14 h-[calc(100vh-3.5rem)] bg-white border-r border-gray-200 transition-all duration-150 ${
          collapsed ? 'w-14' : 'w-56'
        }`}
        aria-label="Workspace Navigation"
      >
        <nav className="flex-1 overflow-y-auto px-2 py-4 space-y-4">
          {visibleGroups.map((group, groupIdx) => (
            <div
              key={group.id}
              className={groupIdx > 0 ? 'pt-3 border-t border-gray-100' : ''}
            >
              {!collapsed && (
                <div className="px-2.5 mb-1.5 text-[11px] font-semibold uppercase tracking-wider text-gray-400">
                  {group.label}
                </div>
              )}
              <ul className="space-y-0.5">
                {group.items.map((item) => {
                  const Icon = item.icon;
                  const active = isItemActive(item);
                  return (
                    <li key={item.id}>
                      <button
                        type="button"
                        onClick={() => handleItemClick(item)}
                        title={collapsed ? item.label : undefined}
                        className={`w-full flex items-center ${
                          collapsed ? 'justify-center px-0 py-2' : 'justify-between px-2.5 py-2'
                        } rounded-md text-sm font-medium transition-colors ${
                          active
                            ? 'bg-indigo-50 text-indigo-700'
                            : 'text-gray-700 hover:bg-gray-100 hover:text-gray-900'
                        }`}
                      >
                        <span className={`flex items-center min-w-0 ${collapsed ? '' : 'gap-2.5'}`}>
                          <Icon
                            className={`h-4 w-4 flex-shrink-0 ${
                              active ? 'text-indigo-600' : 'text-gray-400'
                            }`}
                          />
                          {!collapsed && <span className="truncate">{item.label}</span>}
                        </span>
                        {!collapsed && item.badge && (
                          <span
                            className={`ml-2 text-[11px] px-1.5 py-0.5 rounded-full font-medium flex-shrink-0 ${
                              item.badgeActive
                                ? 'bg-green-100 text-green-700'
                                : 'bg-gray-100 text-gray-600'
                            }`}
                          >
                            {item.badge}
                          </span>
                        )}
                      </button>
                    </li>
                  );
                })}
              </ul>
            </div>
          ))}
        </nav>

        <div className="border-t border-gray-200 p-2">
          <button
            type="button"
            onClick={toggleCollapsed}
            title={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
            className={`w-full flex items-center ${
              collapsed ? 'justify-center px-0' : 'justify-between px-2.5'
            } py-1.5 rounded-md text-xs font-medium text-gray-500 hover:text-gray-800 hover:bg-gray-100 transition-colors`}
          >
            {!collapsed && <span>Collapse</span>}
            {collapsed ? (
              <PanelLeftOpen className="h-4 w-4" />
            ) : (
              <PanelLeftClose className="h-4 w-4" />
            )}
          </button>
        </div>
      </aside>
    </>
  );
};

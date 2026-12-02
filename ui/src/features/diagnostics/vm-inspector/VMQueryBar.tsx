import React, { useRef } from 'react';
import {
  Search,
  Loader2,
  Copy,
  Terminal,
  GitBranch,
  FileSearch,
  History,
  FileCode2,
} from 'lucide-react';
import type { VMInspectorData } from '../../../api';
import type { Version, VMSelection, LogScanSelection, ResourceHistorySelection } from '../../../types';
import { SearchableDropdown } from '../../../components/SearchableDropdown';
import type { ResourceYamlTarget } from '../../../components/ResourceYamlDrawer';

interface VMQueryBarProps {
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  namespace: string;
  vmName: string;
  availableNamespaces: string[];
  availableVMs: string[];
  loadingInventory: boolean;
  loading: boolean;
  copyingMd: boolean;
  hasReport: boolean;
  data?: VMInspectorData;
  onNamespaceChange: (val: string) => void;
  onVmNameChange: (val: string) => void;
  onSubmit: (e: React.FormEvent) => void;
  onCopyMarkdown: () => void;
  onCopyCurl: () => void;
  onOpenMigration?: (selection: VMSelection) => void;
  onOpenLogs?: (selection: LogScanSelection) => void;
  onOpenResourceHistory?: (selection: ResourceHistorySelection) => void;
  onViewResourceYaml?: (target: ResourceYamlTarget) => void;
}

export const VMQueryBar: React.FC<VMQueryBarProps> = ({
  versions,
  selectedVersion,
  onVersionChange,
  namespace,
  vmName,
  availableNamespaces,
  availableVMs,
  loadingInventory,
  loading,
  copyingMd,
  hasReport,
  data,
  onNamespaceChange,
  onVmNameChange,
  onSubmit,
  onCopyMarkdown,
  onCopyCurl,
  onOpenMigration,
  onOpenLogs,
  onOpenResourceHistory,
  onViewResourceYaml,
}) => {
  const vmInputRef = useRef<HTMLInputElement | null>(null);
  const migrations = data?.migrations ?? [];

  return (
    <form
      onSubmit={onSubmit}
      className="bg-white p-4 rounded-lg shadow-sm border border-gray-200 space-y-4"
    >
      <div className="grid grid-cols-1 md:grid-cols-4 gap-3 items-end">
        <div>
          <label className="block text-xs font-medium text-gray-700 mb-1">Version</label>
          <select
            value={selectedVersion}
            onChange={(e) => onVersionChange(e.target.value)}
            className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border px-3 py-2"
          >
            {versions.map((v) => (
              <option key={v.id} value={v.id}>
                {v.id} ({v.name})
              </option>
            ))}
          </select>
        </div>

        <SearchableDropdown
          label="Namespace"
          value={namespace}
          onChange={onNamespaceChange}
          onSelect={() => {
            setTimeout(() => vmInputRef.current?.focus(), 0);
          }}
          options={availableNamespaces}
          loading={loadingInventory}
          disabled={loading}
          placeholder="Select namespace with VMs"
          emptyMessage="No namespaces with VirtualMachines found"
        />

        <SearchableDropdown
          label="VirtualMachine"
          value={vmName}
          onChange={onVmNameChange}
          options={availableVMs}
          loading={loadingInventory}
          disabled={loading || !namespace.trim()}
          placeholder={namespace ? 'Select or search VM' : 'Select a namespace first'}
          emptyMessage="No VirtualMachines in this namespace"
          inputRef={vmInputRef}
        />

        <div className="flex items-center gap-2">
          <button
            type="submit"
            disabled={loading || !selectedVersion || !namespace.trim() || !vmName.trim()}
            className="flex-1 inline-flex justify-center items-center px-3 py-2 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50"
          >
            {loading ? (
              <Loader2 className="h-4 w-4 mr-1.5 animate-spin" />
            ) : (
              <Search className="h-4 w-4 mr-1.5" />
            )}
            {loading ? 'Inspecting...' : 'Inspect VM'}
          </button>
        </div>
      </div>

      {hasReport && (
        <div className="flex items-center justify-end gap-2 pt-2 border-t border-gray-100 flex-wrap">
          {data && onViewResourceYaml && (
            <>
              <button
                type="button"
                onClick={() =>
                  onViewResourceYaml({
                    resourceType: 'virtualmachine.kubevirt.io',
                    namespace: data.vm.namespace,
                    name: data.vm.name,
                    label: `VM ${data.vm.namespace}/${data.vm.name}`,
                  })
                }
                className="inline-flex items-center px-3 py-1.5 border border-indigo-200 text-xs font-medium rounded-md text-indigo-700 bg-indigo-50 hover:bg-indigo-100"
              >
                <FileCode2 className="h-3.5 w-3.5 mr-1.5" />
                View VM YAML
              </button>
              {data.vmi.exists && (
                <button
                  type="button"
                  onClick={() =>
                    onViewResourceYaml({
                      resourceType: 'virtualmachineinstance.kubevirt.io',
                      namespace: data.vm.namespace,
                      name: data.vm.name,
                      label: `VMI ${data.vm.namespace}/${data.vm.name}`,
                    })
                  }
                  className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
                >
                  <FileCode2 className="h-3.5 w-3.5 mr-1.5" />
                  View VMI YAML
                </button>
              )}
            </>
          )}
          {data && migrations.length > 0 && onOpenMigration && (
            <button
              type="button"
              onClick={() => onOpenMigration({ namespace: data.vm.namespace, vmName: data.vm.name })}
              className="inline-flex items-center px-3 py-1.5 border border-indigo-200 text-xs font-medium rounded-md text-indigo-700 bg-indigo-50 hover:bg-indigo-100"
            >
              <GitBranch className="h-3.5 w-3.5 mr-1.5" />
              Check Live Migration →
            </button>
          )}
          {data && onOpenLogs && (
            <button
              type="button"
              onClick={() => onOpenLogs({ query: data.vm.name, scope: 'all' })}
              className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
            >
              <FileSearch className="h-3.5 w-3.5 mr-1.5" />
              Search Logs →
            </button>
          )}
          {data && onOpenResourceHistory && (
            <button
              type="button"
              onClick={() =>
                onOpenResourceHistory({
                  namespace: data.vm.namespace,
                  resourceType: 'virtualmachine',
                  resourceName: data.vm.name,
                })
              }
              className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
            >
              <History className="h-3.5 w-3.5 mr-1.5" />
              Compare Across Versions →
            </button>
          )}
          <button
            type="button"
            onClick={onCopyMarkdown}
            disabled={copyingMd}
            className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50 disabled:opacity-50"
          >
            {copyingMd ? (
              <Loader2 className="h-3.5 w-3.5 mr-1.5 animate-spin" />
            ) : (
              <Copy className="h-3.5 w-3.5 mr-1.5" />
            )}
            Copy Markdown
          </button>
          <button
            type="button"
            onClick={onCopyCurl}
            className="inline-flex items-center px-3 py-1.5 border border-gray-300 text-xs font-medium rounded-md text-gray-700 bg-white hover:bg-gray-50"
          >
            <Terminal className="h-3.5 w-3.5 mr-1.5" />
            Copy API cURL
          </button>
        </div>
      )}
    </form>
  );
};

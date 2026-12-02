import React, { useState, useEffect, useRef } from 'react';
import { Loader2, AlertCircle, Monitor } from 'lucide-react';
import { checkLiveMigration, getDiagnosticsMigrationVMInventory, getDiagnosticsVMInventory, getVirtualMachinePods, type LiveMigrationCheckResult, type PodInfo, type MigrationInfo } from '../../api';
import { useToast } from '../../contexts/ToastContext';
import type { Version, VMSelection } from '../../types';
import { SearchableDropdown } from '../../components/SearchableDropdown';
import { MigrationTimeline } from './MigrationTimeline';
import { CompatibilityResultPanel } from './CompatibilityResultPanel';

interface Props {
  workspaceName: string;
  versions: Version[];
  selectedVersion: string;
  onVersionChange: (versionID: string) => void;
  initialSelection?: VMSelection;
  onSelectionSync?: (selection: VMSelection) => void;
  onOpenVM?: (selection: VMSelection) => void;
}

export const LiveMigrationCheck: React.FC<Props> = ({ workspaceName, versions, selectedVersion, onVersionChange, initialSelection, onSelectionSync, onOpenVM }) => {
  const effectiveVersion = selectedVersion;
  const [namespace, setNamespace] = useState(initialSelection?.namespace || '');
  const [vmName, setVmName] = useState(initialSelection?.vmName || '');
  const [loading, setLoading] = useState(Boolean(initialSelection && selectedVersion));
  const [vmPods, setVmPods] = useState<PodInfo[]>([]);
  const [vmMigrations, setVmMigrations] = useState<MigrationInfo[]>([]);
  const [selectedPod, setSelectedPod] = useState<string | null>(null);
  const [selectedMigrationYaml, setSelectedMigrationYaml] = useState<string | null>(null);
  const [result, setResult] = useState<LiveMigrationCheckResult | null>(null);
  const [onlyWithMigrations, setOnlyWithMigrations] = useState(true);
  const [availableNamespaces, setAvailableNamespaces] = useState<string[]>([]);
  const [vmsByNamespace, setVmsByNamespace] = useState<Record<string, string[]>>({});
  const [migrationCountsByVersion, setMigrationCountsByVersion] = useState<Record<string, number>>({});
  const [loadingInventory, setLoadingInventory] = useState(false);
  const vmInputRef = useRef<HTMLInputElement | null>(null);
  const searchReqRef = useRef(0);
  const podCheckReqRef = useRef(0);
  const manualSkipKeyRef = useRef<string>('');
  const { showError } = useToast();

  useEffect(() => {
    if (!initialSelection || !effectiveVersion) return;
    const key = `${effectiveVersion}/${initialSelection.namespace}/${initialSelection.vmName}`;
    if (manualSkipKeyRef.current === key) {
      manualSkipKeyRef.current = '';
      return;
    }
    let cancelled = false;
    setNamespace(initialSelection.namespace);
    setVmName(initialSelection.vmName);
    setLoading(true);
    getVirtualMachinePods(workspaceName, effectiveVersion, initialSelection.namespace, initialSelection.vmName)
      .then((data) => {
        if (cancelled) return;
        if (data.error) showError(data.error);
        else {
          setVmPods(data.pods);
          setVmMigrations(data.migrations || []);
        }
      })
      .catch(() => { if (!cancelled) showError('Failed to get VirtualMachine pods'); })
      .finally(() => { if (!cancelled) setLoading(false); });
    return () => { cancelled = true; };
  }, [workspaceName, effectiveVersion, initialSelection, showError]);

  // Fetch VMIM counts per version to display in the Version dropdown
  useEffect(() => {
    if (versions.length === 0) return;
    let cancelled = false;
    const loadCounts = async () => {
      const entries = await Promise.all(
        versions.map(async (v) => {
          try {
            const inv = await getDiagnosticsMigrationVMInventory(workspaceName, v.id);
            return [v.id, inv.totalMigrations ?? 0] as const;
          } catch {
            return null;
          }
        })
      );
      if (!cancelled) {
        const counts: Record<string, number> = {};
        for (const entry of entries) {
          if (entry) {
            counts[entry[0]] = entry[1];
          }
        }
        setMigrationCountsByVersion(counts);
      }
    };
    loadCounts();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, versions]);

  useEffect(() => {
    if (!effectiveVersion) return;
    let cancelled = false;
    const load = async () => {
      setLoadingInventory(true);
      try {
        const inv = onlyWithMigrations
          ? await getDiagnosticsMigrationVMInventory(workspaceName, effectiveVersion)
          : await getDiagnosticsVMInventory(workspaceName, effectiveVersion);
        if (!cancelled) {
          setAvailableNamespaces(inv.namespaces || []);
          setVmsByNamespace(inv.vmsByNamespace || {});
        }
      } catch (error) {
        console.error('Failed to load VM inventory', error);
        if (!cancelled) {
          setAvailableNamespaces([]);
          setVmsByNamespace({});
        }
      } finally {
        if (!cancelled) {
          setLoadingInventory(false);
        }
      }
    };
    load();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, effectiveVersion, onlyWithMigrations]);

  const availableVMs = namespace ? (vmsByNamespace[namespace] || []) : [];

  const clearResults = () => {
    searchReqRef.current += 1;
    podCheckReqRef.current += 1;
    setVmPods([]);
    setVmMigrations([]);
    setSelectedPod(null);
    setSelectedMigrationYaml(null);
    setResult(null);
  };

  const handleSearch = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!effectiveVersion || !namespace || !vmName) return;

    manualSkipKeyRef.current = `${effectiveVersion}/${namespace}/${vmName}`;
    onSelectionSync?.({ namespace, vmName });
    clearResults();
    const reqId = ++searchReqRef.current;
    setLoading(true);
    try {
      const data = await getVirtualMachinePods(workspaceName, effectiveVersion, namespace, vmName);
      if (searchReqRef.current !== reqId) return;
      if (data.error) {
        showError(data.error);
      } else {
        setVmPods(data.pods);
        setVmMigrations(data.migrations || []);
      }
    } catch (error) {
      if (searchReqRef.current !== reqId) return;
      console.error('Failed to get VM pods', error);
      const errorMessage = (error as { response?: { data?: { error?: string } } })?.response?.data?.error || 'Failed to get VirtualMachine pods';
      showError(errorMessage);
    } finally {
      if (searchReqRef.current === reqId) {
        setLoading(false);
      }
    }
  };

  const handlePodCheck = async (podName: string) => {
    if (!effectiveVersion || !namespace) return;

    const reqId = ++podCheckReqRef.current;
    setSelectedPod(podName);
    setSelectedMigrationYaml(null);
    setResult(null);
    try {
      const data = await checkLiveMigration(workspaceName, effectiveVersion, namespace, podName);
      if (podCheckReqRef.current !== reqId) return;
      setResult(data);
    } catch (error) {
      if (podCheckReqRef.current !== reqId) return;
      console.error('Failed to check live migration', error);
      const errorMessage = (error as { response?: { data?: { error?: string } } })?.response?.data?.error || 'Failed to check live migration';
      showError(errorMessage);
      setResult(null);
    }
  };

  return (
    <div className="space-y-6">
      <div className="bg-white shadow rounded-lg p-6">
        <h3 className="text-lg font-medium text-gray-900 mb-4">Live Migration Check</h3>
        
        <form onSubmit={handleSearch} className="space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-end justify-between gap-3">
            <div className="flex-1">
              <label className="block text-sm font-medium text-gray-700 mb-1">
                Version
              </label>
              <select
                value={effectiveVersion}
                onChange={(e) => {
                  onVersionChange(e.target.value);
                  setNamespace('');
                  setVmName('');
                }}
                className="w-full rounded-md border-gray-300 shadow-sm focus:border-indigo-500 focus:ring-indigo-500 sm:text-sm border p-2"
              >
                <option value="" disabled>Select a version</option>
                {versions.map((v) => {
                  const hasMigrations = (migrationCountsByVersion[v.id] ?? 0) > 0;
                  return (
                    <option key={v.id} value={v.id}>
                      {v.id}{hasMigrations ? ' (has VMIM)' : ''}
                    </option>
                  );
                })}
              </select>
            </div>
            <label className="inline-flex items-center gap-2 text-xs text-gray-700 pb-2.5 cursor-pointer select-none">
              <input
                type="checkbox"
                checked={onlyWithMigrations}
                disabled={loading}
                onChange={(e) => {
                  setOnlyWithMigrations(e.target.checked);
                  setNamespace('');
                  setVmName('');
                  clearResults();
                }}
                className="rounded border-gray-300 text-indigo-600 focus:ring-indigo-500"
              />
              Only VMs with migration records (VMIM)
            </label>
          </div>

          <div className="grid grid-cols-2 gap-4">
            <SearchableDropdown
              label="Namespace"
              value={namespace}
              onChange={(val) => {
                setNamespace(val);
                setVmName('');
                clearResults();
              }}
              onSelect={() => {
                setTimeout(() => vmInputRef.current?.focus(), 0);
              }}
              options={availableNamespaces}
              loading={loadingInventory}
              disabled={loading}
              placeholder={onlyWithMigrations ? 'Select namespace with migrations' : 'Select namespace with VMs'}
              emptyMessage={onlyWithMigrations ? 'No VirtualMachineInstanceMigrations found' : 'No namespaces with VirtualMachines found'}
            />

            <SearchableDropdown
              label="VirtualMachine Name"
              value={vmName}
              onChange={(val) => { setVmName(val); clearResults(); }}
              options={availableVMs}
              loading={loadingInventory}
              disabled={loading || !namespace.trim()}
              placeholder={namespace ? 'Select or search VM' : 'Select a namespace first'}
              emptyMessage={onlyWithMigrations ? 'No migrated VMs in this namespace' : 'No VirtualMachines in this namespace'}
              inputRef={vmInputRef}
            />
          </div>

          <div className="flex flex-wrap items-center gap-3">
            <button
              type="submit"
              disabled={loading || !effectiveVersion || !namespace || !vmName}
              className="inline-flex items-center px-4 py-2 border border-transparent text-sm font-medium rounded-md text-white bg-indigo-600 hover:bg-indigo-700 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              {loading ? <Loader2 className="h-4 w-4 mr-2 animate-spin" /> : <AlertCircle className="h-4 w-4 mr-2" />}
              {loading ? 'Searching...' : 'Search VirtualMachine'}
            </button>
            {onOpenVM && namespace.trim() && vmName.trim() && (
              <button
                type="button"
                onClick={() => onOpenVM({ namespace: namespace.trim(), vmName: vmName.trim() })}
                className="inline-flex items-center px-3 py-2 border border-indigo-200 text-sm font-medium rounded-md text-indigo-700 bg-indigo-50 hover:bg-indigo-100"
              >
                <Monitor className="h-4 w-4 mr-1.5" />
                Inspect VM →
              </button>
            )}
          </div>
        </form>
      </div>

      {(vmPods.length > 0 || vmMigrations.length > 0) && (
        <MigrationTimeline
          namespace={namespace}
          vmName={vmName}
          pods={vmPods}
          migrations={vmMigrations}
          selectedPod={selectedPod || ''}
          selectedMigrationYaml={selectedMigrationYaml}
          onSelectPod={handlePodCheck}
          onSelectMigrationYaml={setSelectedMigrationYaml}
          onOpenVM={onOpenVM}
        />
      )}

      {result && <CompatibilityResultPanel result={result} />}
    </div>
  );
};

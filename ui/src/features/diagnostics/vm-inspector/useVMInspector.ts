import { useState, useEffect, useRef } from 'react';
import {
  getDiagnosticsVMInventory,
  getDiagnosticsVM,
  getDiagnosticsVMMarkdown,
  getDiagnosticsVMApiUrl,
  type DiagnosticReport,
  type VMInspectorData,
} from '../../../api';
import type { VMSelection } from '../../../types';
import { useToast } from '../../../contexts/ToastContext';
import { extractApiError } from '../shared/utils';

interface UseVMInspectorParams {
  workspaceName: string;
  selectedVersion: string;
  initialSelection?: VMSelection;
  onSelectionSync?: (selection: VMSelection) => void;
}

export function useVMInspector({
  workspaceName,
  selectedVersion,
  initialSelection,
  onSelectionSync,
}: UseVMInspectorParams) {
  const [namespace, setNamespace] = useState(initialSelection?.namespace || '');
  const [vmName, setVmName] = useState(initialSelection?.vmName || '');
  const [availableNamespaces, setAvailableNamespaces] = useState<string[]>([]);
  const [vmsByNamespace, setVmsByNamespace] = useState<Record<string, string[]>>({});
  const [loadingInventory, setLoadingInventory] = useState(false);
  const manualSkipKeyRef = useRef<string>('');

  const [report, setReport] = useState<DiagnosticReport<VMInspectorData> | null>(null);
  const [loading, setLoading] = useState(Boolean(initialSelection && selectedVersion));
  const [error, setError] = useState<string | null>(null);
  const [copyingMd, setCopyingMd] = useState(false);
  const { showSuccess, showError } = useToast();

  useEffect(() => {
    if (!initialSelection || !selectedVersion) return;
    const key = `${selectedVersion}/${initialSelection.namespace}/${initialSelection.vmName}`;
    if (manualSkipKeyRef.current === key) {
      manualSkipKeyRef.current = '';
      return;
    }
    let cancelled = false;
    setNamespace(initialSelection.namespace);
    setVmName(initialSelection.vmName);
    setLoading(true);
    setError(null);
    getDiagnosticsVM(
      workspaceName,
      selectedVersion,
      initialSelection.namespace,
      initialSelection.vmName
    )
      .then((data) => {
        if (!cancelled) setReport(data);
      })
      .catch((err: unknown) => {
        if (!cancelled) setError(extractApiError(err, 'Failed to inspect VirtualMachine'));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [workspaceName, selectedVersion, initialSelection]);

  useEffect(() => {
    if (!selectedVersion) return;
    let cancelled = false;
    const load = async () => {
      setLoadingInventory(true);
      try {
        const inv = await getDiagnosticsVMInventory(workspaceName, selectedVersion);
        if (!cancelled) {
          setAvailableNamespaces(inv.namespaces || []);
          setVmsByNamespace(inv.vmsByNamespace || {});
        }
      } catch {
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
  }, [workspaceName, selectedVersion]);

  const availableVMs = namespace ? vmsByNamespace[namespace] || [] : [];

  const handleNamespaceChange = (val: string) => {
    setNamespace(val);
    setVmName('');
    setReport(null);
  };

  const handleVmNameChange = (val: string) => {
    setVmName(val);
    setReport(null);
  };

  const handleInspect = async (e: React.FormEvent) => {
    e.preventDefault();
    const ns = namespace.trim();
    const vm = vmName.trim();
    if (!selectedVersion || !ns || !vm) return;

    manualSkipKeyRef.current = `${selectedVersion}/${ns}/${vm}`;
    onSelectionSync?.({ namespace: ns, vmName: vm });
    setLoading(true);
    setError(null);
    try {
      const data = await getDiagnosticsVM(workspaceName, selectedVersion, ns, vm);
      setReport(data);
    } catch (err: unknown) {
      setError(extractApiError(err, 'Failed to inspect VirtualMachine'));
      setReport(null);
    } finally {
      setLoading(false);
    }
  };

  const handleCopyMarkdown = async () => {
    if (!selectedVersion || !namespace.trim() || !vmName.trim()) return;
    setCopyingMd(true);
    try {
      const md = await getDiagnosticsVMMarkdown(
        workspaceName,
        selectedVersion,
        namespace.trim(),
        vmName.trim()
      );
      await navigator.clipboard.writeText(md);
      showSuccess('Copied VM Inspector Markdown report to clipboard!');
    } catch {
      showError('Failed to copy Markdown report');
    } finally {
      setCopyingMd(false);
    }
  };

  const handleCopyCurl = async () => {
    if (!selectedVersion || !namespace.trim() || !vmName.trim()) return;
    const url = getDiagnosticsVMApiUrl(
      workspaceName,
      selectedVersion,
      namespace.trim(),
      vmName.trim(),
      'markdown'
    );
    await navigator.clipboard.writeText(`curl -s "${url}"`);
    showSuccess('Copied VM Inspector API cURL command to clipboard!');
  };

  return {
    namespace,
    vmName,
    availableNamespaces,
    availableVMs,
    loadingInventory,
    report,
    loading,
    error,
    copyingMd,
    handleNamespaceChange,
    handleVmNameChange,
    handleInspect,
    handleCopyMarkdown,
    handleCopyCurl,
  };
}

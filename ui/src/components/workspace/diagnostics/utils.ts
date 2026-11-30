import { useState, useEffect, useCallback, useRef } from 'react';
import type { DiagnosticReport } from '../../../api/client';

export function extractApiError(err: unknown, fallback: string): string {
  if (err && typeof err === 'object' && 'response' in err) {
    const resp = (err as { response?: { data?: unknown } }).response;
    if (typeof resp?.data === 'string' && resp.data.trim() !== '') {
      return resp.data;
    }
  }
  return fallback;
}

export function useAutoDiagnostic<T>(
  workspaceName: string,
  selectedVersion: string,
  fetcher: (workspaceName: string, versionID: string) => Promise<DiagnosticReport<T>>,
  fallbackError: string
) {
  const [report, setReport] = useState<DiagnosticReport<T> | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const requestIdRef = useRef(0);

  const reload = useCallback(async () => {
    if (!selectedVersion) return;
    const reqId = ++requestIdRef.current;
    setLoading(true);
    setError(null);
    try {
      const data = await fetcher(workspaceName, selectedVersion);
      if (requestIdRef.current === reqId) setReport(data);
    } catch (err: unknown) {
      if (requestIdRef.current === reqId) {
        setError(extractApiError(err, fallbackError));
        setReport(null);
      }
    } finally {
      if (requestIdRef.current === reqId) setLoading(false);
    }
  }, [workspaceName, selectedVersion, fetcher, fallbackError]);

  useEffect(() => {
    if (!selectedVersion) return;
    let cancelled = false;
    const reqId = ++requestIdRef.current;
    const load = async () => {
      setLoading(true);
      setError(null);
      try {
        const data = await fetcher(workspaceName, selectedVersion);
        if (!cancelled && requestIdRef.current === reqId) setReport(data);
      } catch (err: unknown) {
        if (!cancelled && requestIdRef.current === reqId) {
          setError(extractApiError(err, fallbackError));
          setReport(null);
        }
      } finally {
        if (!cancelled && requestIdRef.current === reqId) setLoading(false);
      }
    };
    load();
    return () => {
      cancelled = true;
    };
  }, [workspaceName, selectedVersion, fetcher, fallbackError]);

  return { report, loading, error, reload };
}

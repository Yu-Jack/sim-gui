import React, { useRef, useState } from 'react';
import ReactMarkdown, { type Components } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { ArrowRight, GitCompareArrows, Loader2, RefreshCw } from 'lucide-react';
import { getDiagnosticsOverviewComparisonMarkdown } from '../../../api';
import type { Version } from '../../../types';
import { extractApiError } from '../shared/utils';

interface OverviewComparisonProps {
  workspaceName: string;
  versions: Version[];
}

const markdownComponents: Components = {
  h1: ({ children }) => <h2 className="mb-5 text-xl font-semibold tracking-tight text-slate-950">{children}</h2>,
  h2: ({ children }) => (
    <h2 className="mb-4 mt-9 border-b border-slate-200 pb-2 text-sm font-bold uppercase tracking-[0.16em] text-slate-500 first:mt-0">
      {children}
    </h2>
  ),
  h3: ({ children }) => (
    <h3 className="mb-3 mt-7 flex items-center gap-2 font-mono text-sm font-semibold text-slate-800">
      <span className="h-px w-5 bg-amber-500" />
      {children}
    </h3>
  ),
  table: ({ children }) => (
    <div className="-mx-1 mb-6 overflow-x-auto rounded-lg border border-slate-200">
      <table className="min-w-full border-collapse text-left text-xs">{children}</table>
    </div>
  ),
  thead: ({ children }) => <thead className="bg-slate-100 text-slate-600">{children}</thead>,
  th: ({ children }) => (
    <th className="border-b border-slate-200 px-3 py-2.5 font-mono font-semibold">{children}</th>
  ),
  td: ({ children }) => <td className="border-b border-slate-100 px-3 py-2.5 text-slate-700">{children}</td>,
  ul: ({ children }) => <ul className="mb-5 space-y-2 pl-5 text-sm text-slate-700">{children}</ul>,
  li: ({ children }) => <li className="marker:text-amber-600">{children}</li>,
  p: ({ children }) => <p className="mb-3 text-sm leading-6 text-slate-600">{children}</p>,
  strong: ({ children }) => {
    const label = React.Children.toArray(children)
      .filter((child): child is string => typeof child === 'string')
      .join('');
    const tone = label.startsWith('New')
      ? 'text-rose-700'
      : label.startsWith('Changed')
        ? 'text-amber-700'
        : label.startsWith('Ongoing')
          ? 'text-sky-700'
          : label.startsWith('Not observed')
            ? 'text-stone-700'
            : label.startsWith('Cannot compare')
              ? 'text-slate-700'
              : label.startsWith('Confirmed resolved')
                ? 'text-emerald-700'
                : 'text-slate-950';
    return <strong className={`font-semibold ${tone}`}>{children}</strong>;
  },
};

const formatSnapshotDate = (value: string) => {
  if (!value) return 'Date unavailable';
  const date = new Date(value);
  return Number.isNaN(date.getTime())
    ? value
    : new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date);
};

export const OverviewComparison: React.FC<OverviewComparisonProps> = ({ workspaceName, versions }) => {
  const [selection, setSelection] = useState<{ workspaceName: string; versionIDs: string[] } | null>(null);
  const [markdown, setMarkdown] = useState('');
  const [hasCompared, setHasCompared] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const requestID = useRef(0);

  const selectedVersionIDs = selection?.workspaceName === workspaceName
    ? versions.filter((version) => selection.versionIDs.includes(version.id)).map((version) => version.id)
    : versions.map((version) => version.id);

  const handleToggleVersion = (versionID: string) => {
    requestID.current += 1;
    setLoading(false);
    setError(null);
    setMarkdown('');
    setHasCompared(false);
    const selected = new Set(selectedVersionIDs);
    if (selected.has(versionID)) selected.delete(versionID);
    else selected.add(versionID);
    setSelection({
      workspaceName,
      versionIDs: versions.filter((version) => selected.has(version.id)).map((version) => version.id),
    });
  };

  const runComparison = async () => {
    if (selectedVersionIDs.length < 2) return;
    const currentRequest = ++requestID.current;
    const refresh = hasCompared;
    setLoading(true);
    setError(null);
    setMarkdown('');
    try {
      const report = await getDiagnosticsOverviewComparisonMarkdown(workspaceName, selectedVersionIDs, refresh);
      if (requestID.current === currentRequest) {
        setMarkdown(report);
        setHasCompared(true);
      }
    } catch (err: unknown) {
      if (requestID.current === currentRequest) {
        setError(extractApiError(err, 'Could not compare these versions.'));
      }
    } finally {
      if (requestID.current === currentRequest) setLoading(false);
    }
  };

  return (
    <div className="space-y-5">
      <section className="relative overflow-hidden rounded-xl border border-slate-800 bg-[#18252d] text-[#f3f1e9] shadow-sm">
        <div className="pointer-events-none absolute inset-0 opacity-30 [background-image:linear-gradient(115deg,transparent_0%,transparent_62%,#d87543_62%,#d87543_62.2%,transparent_62.2%),linear-gradient(25deg,transparent_0%,transparent_78%,#8fa6a1_78%,#8fa6a1_78.15%,transparent_78.15%)]" />
        <div className="relative flex flex-wrap items-end justify-between gap-5 px-6 py-6 sm:px-8 sm:py-7">
          <div className="max-w-2xl">
            <div className="mb-3 flex items-center gap-2 font-mono text-[10px] font-semibold uppercase tracking-[0.24em] text-amber-300">
              <GitCompareArrows className="h-4 w-4" />
              Overview / Change review
            </div>
            <h2 className="text-2xl font-semibold tracking-tight sm:text-3xl">Across snapshots</h2>
            <p className="mt-2 max-w-xl text-sm leading-6 text-slate-300">
              Follow finding status from one collected version to the next. Missing evidence is kept distinct from a confirmed recovery.
            </p>
          </div>
          <div className="rounded-lg border border-white/15 bg-white/[0.06] px-4 py-3">
            <div className="font-mono text-[10px] uppercase tracking-[0.16em] text-slate-400">Selected sequence</div>
            <div className="mt-2 flex min-h-5 items-center gap-2 font-mono text-sm font-semibold text-white">
              {selectedVersionIDs.length > 0
                ? selectedVersionIDs.map((versionID, index) => (
                    <React.Fragment key={versionID}>
                      {index > 0 && <ArrowRight className="h-3.5 w-3.5 text-amber-400" />}
                      <span>{versionID}</span>
                    </React.Fragment>
                  ))
                : <span className="text-slate-400">No versions selected</span>}
            </div>
          </div>
        </div>
      </section>

      <section className="rounded-xl border border-[#deddd4] bg-[#f7f6f0] p-4 sm:p-5">
        <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold text-slate-900">Choose snapshots</h3>
            <p className="mt-1 text-xs text-slate-500">
              Versions are compared in workspace order. Select at least two.
            </p>
          </div>
          <span className="font-mono text-xs text-slate-500">
            {selectedVersionIDs.length} / {versions.length} selected
          </span>
        </div>
        {versions.length === 0 ? (
          <p className="rounded-lg border border-dashed border-slate-300 bg-white px-4 py-5 text-sm text-slate-500">
            No versions are available in this workspace.
          </p>
        ) : (
          <div className="grid gap-2 sm:grid-cols-2 xl:grid-cols-3">
            {versions.map((version, index) => {
              const checked = selectedVersionIDs.includes(version.id);
              return (
                <label
                  key={version.id}
                  className={`group flex cursor-pointer items-start gap-3 rounded-lg border px-3.5 py-3 transition-colors ${
                    checked
                      ? 'border-amber-500 bg-white shadow-sm'
                      : 'border-slate-200 bg-white/60 hover:border-slate-400 hover:bg-white'
                  }`}
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => handleToggleVersion(version.id)}
                    className="mt-1 h-4 w-4 shrink-0 accent-amber-600"
                    aria-label={`Include version ${version.id}`}
                  />
                  <span className="min-w-0 flex-1">
                    <span className="flex items-center justify-between gap-2">
                      <span className="font-mono text-sm font-semibold text-slate-900">{version.id}</span>
                      <span className="font-mono text-[10px] uppercase tracking-wider text-slate-400">
                        {String(index + 1).padStart(2, '0')}
                      </span>
                    </span>
                    <span className="mt-1 block truncate text-xs text-slate-600">
                      {version.supportBundleName || version.name || version.type || 'Version'}
                    </span>
                    <span className="mt-1 block text-[11px] text-slate-400">
                      {formatSnapshotDate(version.createdAt)}
                    </span>
                  </span>
                </label>
              );
            })}
          </div>
        )}

        <div className="mt-4 flex flex-wrap items-center justify-between gap-3 border-t border-[#e4e2d9] pt-4">
          <p className="max-w-xl text-xs leading-5 text-slate-500">
            Stopped versions or incomplete bundles remain visible as “Cannot compare”; absence alone is not marked resolved.
          </p>
          <button
            type="button"
            onClick={runComparison}
            disabled={loading || selectedVersionIDs.length < 2}
            className="inline-flex items-center gap-2 rounded-md bg-[#b94f2f] px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-[#a64327] disabled:cursor-not-allowed disabled:opacity-45"
          >
            {loading
              ? <Loader2 className="h-4 w-4 animate-spin" />
              : <RefreshCw className="h-4 w-4" />}
            {loading ? 'Comparing snapshots…' : hasCompared ? 'Refresh comparison' : 'Run comparison'}
          </button>
        </div>
      </section>

      {error && (
        <div role="alert" className="rounded-lg border border-rose-200 bg-rose-50 px-4 py-3 text-sm text-rose-800">
          {error}
        </div>
      )}

      {loading && !markdown && (
        <div role="status" className="flex items-center gap-3 rounded-lg border border-slate-200 bg-white px-5 py-8 text-sm text-slate-500">
          <Loader2 className="h-5 w-5 animate-spin text-amber-600" />
          Running overview against {selectedVersionIDs.length} selected versions…
        </div>
      )}

      {markdown && (
        <section className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 bg-slate-50 px-5 py-3.5">
            <div>
              <h3 className="text-sm font-semibold text-slate-900">Comparison report</h3>
              <p className="mt-0.5 text-xs text-slate-500">Adjacent versions · evidence-aware status</p>
            </div>
            <span className="font-mono text-[10px] uppercase tracking-[0.14em] text-slate-400">Markdown report</span>
          </div>
          <div className="overflow-x-auto px-4 py-6 sm:px-6">
            <ReactMarkdown remarkPlugins={[remarkGfm]} components={markdownComponents}>
              {markdown}
            </ReactMarkdown>
          </div>
        </section>
      )}
    </div>
  );
};

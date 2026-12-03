import React, { useMemo } from 'react';

interface LabelDiffViewProps {
  oldLabels?: Record<string, string>;
  newLabels?: Record<string, string>;
  prefixes: string[];
  compareVersionId?: string;
}

const matches = (key: string, prefixes: string[]) =>
  prefixes.length === 0 || prefixes.some((p) => key.startsWith(p));

/** Shows labels matching the prefixes, highlighting changes against the compared version. */
export const LabelDiffView: React.FC<LabelDiffViewProps> = ({
  oldLabels,
  newLabels,
  prefixes,
  compareVersionId,
}) => {
  const rows = useMemo(() => {
    const current = newLabels ?? {};
    const previous = oldLabels;
    const keys = new Set(Object.keys(current).filter((k) => matches(k, prefixes)));
    if (previous) Object.keys(previous).filter((k) => matches(k, prefixes)).forEach((k) => keys.add(k));
    return Array.from(keys)
      .sort()
      .map((key) => {
        const now = current[key];
        const before = previous?.[key];
        let kind: 'added' | 'removed' | 'changed' | 'same' = 'same';
        if (previous) {
          if (before === undefined) kind = 'added';
          else if (now === undefined) kind = 'removed';
          else if (before !== now) kind = 'changed';
        }
        return { key, before, now, kind };
      });
  }, [oldLabels, newLabels, prefixes]);

  const counts = rows.reduce(
    (acc, r) => ({ ...acc, [r.kind]: acc[r.kind] + 1 }),
    { added: 0, removed: 0, changed: 0, same: 0 },
  );

  if (rows.length === 0) {
    return <div className="p-8 text-center text-gray-500 text-sm">No labels match these prefixes.</div>;
  }

  const tone = {
    added: 'bg-green-50 text-green-800',
    removed: 'bg-red-50 text-red-800 line-through',
    changed: 'bg-yellow-50 text-yellow-900',
    same: 'text-gray-600',
  };

  return (
    <div className="text-xs">
      <div className="px-4 py-2 border-b bg-gray-50 text-gray-600 flex gap-3">
        <span>{rows.length - counts.removed} matching labels</span>
        {oldLabels && (
          <>
            <span className="text-gray-400">vs {compareVersionId}:</span>
            <span className="text-green-700">+{counts.added} added</span>
            <span className="text-red-700">-{counts.removed} removed</span>
            <span className="text-yellow-700">~{counts.changed} changed</span>
          </>
        )}
      </div>
      <table className="min-w-full font-mono">
        <tbody className="divide-y divide-gray-100">
          {rows.map((r) => (
            <tr key={r.key} className={tone[r.kind]}>
              <td className="px-4 py-1.5 w-6">
                {r.kind === 'added' ? '+' : r.kind === 'removed' ? '-' : r.kind === 'changed' ? '~' : ''}
              </td>
              <td className="px-2 py-1.5 break-all">{r.key}</td>
              <td className="px-4 py-1.5 whitespace-nowrap">
                {r.kind === 'changed' ? `${r.before} → ${r.now}` : (r.now ?? r.before)}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};

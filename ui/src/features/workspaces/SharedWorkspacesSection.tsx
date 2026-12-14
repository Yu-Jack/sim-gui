import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { ArrowUpRight, Folder, Loader2, Users } from 'lucide-react';
import { getServerCapabilities, getSharedWorkspaces } from '../../api';
import type { SharedWorkspace } from '../../api';
import { getWorkspaceDisplayName } from '../../utils/workspace';

export function SharedWorkspacesSection() {
  const [visible, setVisible] = useState(false);
  const [loading, setLoading] = useState(true);
  const [workspaces, setWorkspaces] = useState<SharedWorkspace[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    const load = async () => {
      try {
        const capabilities = await getServerCapabilities();
        if (!active || capabilities.authMode !== 'oauth') return;
        setVisible(true);
        const shared = await getSharedWorkspaces();
        if (active) setWorkspaces(shared);
      } catch (loadError) {
        console.error('Failed to load shared workspaces', loadError);
        if (active) setError('Unable to load workspaces shared with you.');
      } finally {
        if (active) setLoading(false);
      }
    };
    void load();
    return () => { active = false; };
  }, []);

  if (!visible) return null;

  return (
    <section className="overflow-hidden rounded-xl border border-slate-200 bg-white shadow-sm">
      <header className="flex items-center justify-between border-b border-slate-200 bg-slate-50 px-5 py-4">
        <div className="flex items-center gap-3">
          <div className="rounded-lg bg-slate-900 p-2 text-white"><Users size={17} /></div>
          <div>
            <h2 className="text-sm font-semibold text-slate-900">Shared with me</h2>
            <p className="text-xs text-slate-500">Read-only workspace access</p>
          </div>
        </div>
        <span className="font-mono text-xs text-slate-400">{workspaces.length.toString().padStart(2, '0')}</span>
      </header>
      {loading ? (
        <div className="flex items-center gap-2 px-5 py-6 text-sm text-slate-500"><Loader2 size={16} className="animate-spin" />Checking shared access…</div>
      ) : error ? (
        <p role="alert" className="px-5 py-6 text-sm text-red-700">{error}</p>
      ) : workspaces.length === 0 ? (
        <p className="px-5 py-6 text-sm text-slate-500">Workspaces shared with your account will appear here.</p>
      ) : (
        <div className="grid grid-cols-1 gap-3 p-4 sm:grid-cols-2 lg:grid-cols-3">
          {workspaces.map(({ owner, ownerLogin, workspace, sharedAt }) => (
            <Link key={`${owner}/${workspace.name}`} to={`/shared/${encodeURIComponent(owner)}/workspaces/${encodeURIComponent(workspace.name)}`}
              className="group rounded-lg border border-slate-200 p-4 transition hover:border-indigo-300 hover:bg-indigo-50/40">
              <div className="flex items-start justify-between gap-3">
                <div className="flex min-w-0 items-center gap-3">
                  <div className="rounded-md bg-indigo-100 p-2 text-indigo-700"><Folder size={17} /></div>
                  <div className="min-w-0">
                    <p className="truncate text-sm font-medium text-slate-900">{getWorkspaceDisplayName(workspace)}</p>
                    <p className="truncate text-xs text-slate-500">by {ownerLogin || owner}</p>
                  </div>
                </div>
                <ArrowUpRight size={16} className="shrink-0 text-slate-400 transition group-hover:text-indigo-700" />
              </div>
              <div className="mt-4 flex items-center justify-between border-t border-slate-100 pt-3 text-xs text-slate-500">
                <span>{workspace.versions.length} versions</span>
                <span>Shared {new Date(sharedAt).toLocaleDateString()}</span>
              </div>
            </Link>
          ))}
        </div>
      )}
    </section>
  );
}

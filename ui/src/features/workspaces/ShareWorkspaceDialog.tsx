import { useEffect, useState } from 'react';
import type { FormEvent } from 'react';
import { AxiosError } from 'axios';
import { Loader2, Share2, Trash2, UserRoundPlus, X } from 'lucide-react';
import { getWorkspaceShares, revokeWorkspaceShare, shareWorkspace } from '../../api';
import type { ShareRecipient } from '../../api';

interface ShareWorkspaceDialogProps {
  workspace: string;
  onClose: () => void;
}

function responseMessage(error: unknown): string {
  if (error instanceof AxiosError && typeof error.response?.data === 'string') {
    return error.response.data.trim();
  }
  return error instanceof Error ? error.message : 'Workspace sharing request failed.';
}

export function ShareWorkspaceDialog({ workspace, onClose }: ShareWorkspaceDialogProps) {
  const [recipients, setRecipients] = useState<ShareRecipient[]>([]);
  const [login, setLogin] = useState('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [revoking, setRevoking] = useState<string | null>(null);
  const [confirming, setConfirming] = useState<string | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    let active = true;
    getWorkspaceShares(workspace).then((data) => {
      if (active) setRecipients(data);
    }).catch((loadError: unknown) => {
      if (active) setError(responseMessage(loadError));
    }).finally(() => {
      if (active) setLoading(false);
    });
    return () => { active = false; };
  }, [workspace]);

  async function addRecipient(event: FormEvent) {
    event.preventDefault();
    const recipientLogin = login.trim();
    if (!recipientLogin || saving) return;
    setSaving(true);
    setError('');
    try {
      const recipient = await shareWorkspace(workspace, recipientLogin);
      setRecipients((current) => [...current, recipient]);
      setLogin('');
    } catch (requestError) {
      setError(responseMessage(requestError));
    } finally {
      setSaving(false);
    }
  }

  async function removeRecipient(user: string) {
    setRevoking(user);
    setError('');
    try {
      await revokeWorkspaceShare(workspace, user);
      setRecipients((current) => current.filter((recipient) => recipient.user !== user));
      setConfirming(null);
    } catch (requestError) {
      setError(responseMessage(requestError));
    } finally {
      setRevoking(null);
    }
  }

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/50 p-4" role="presentation" onMouseDown={(event) => {
      if (event.target === event.currentTarget) onClose();
    }}>
      <section role="dialog" aria-modal="true" aria-labelledby="share-workspace-title"
        className="w-full max-w-lg overflow-hidden rounded-xl border border-slate-200 bg-white shadow-2xl">
        <header className="flex items-start justify-between border-b border-slate-200 bg-slate-50 px-6 py-5">
          <div className="flex items-start gap-3">
            <div className="rounded-lg bg-indigo-100 p-2 text-indigo-700"><Share2 size={18} /></div>
            <div>
              <h2 id="share-workspace-title" className="text-lg font-semibold text-slate-900">Share workspace</h2>
              <p className="mt-1 text-sm text-slate-600">{workspace}</p>
            </div>
          </div>
          <button type="button" onClick={onClose} aria-label="Close sharing dialog"
            className="rounded-md p-1.5 text-slate-500 hover:bg-slate-200 hover:text-slate-900">
            <X size={18} />
          </button>
        </header>

        <div className="space-y-6 px-6 py-5">
          <p className="text-sm leading-6 text-slate-600">
            Invited people can view this workspace and use read-only AI analysis. They cannot change it, start simulators, or export kubeconfigs. They must sign in to sim-gui once before you can add them.
          </p>

          <form onSubmit={addRecipient} className="flex gap-2">
            <label htmlFor="share-recipient-login" className="sr-only">GitHub username</label>
            <input id="share-recipient-login" value={login} onChange={(event) => setLogin(event.target.value)}
              placeholder="GitHub username" autoComplete="off" disabled={saving}
              className="min-w-0 flex-1 rounded-md border border-slate-300 px-3 py-2 text-sm text-slate-900 outline-none focus:border-indigo-500 focus:ring-2 focus:ring-indigo-100 disabled:bg-slate-100" />
            <button type="submit" disabled={!login.trim() || saving}
              className="inline-flex items-center gap-2 rounded-md bg-indigo-700 px-3 py-2 text-sm font-medium text-white hover:bg-indigo-800 disabled:cursor-not-allowed disabled:opacity-50">
              {saving ? <Loader2 size={16} className="animate-spin" /> : <UserRoundPlus size={16} />}
              Add
            </button>
          </form>

          <div>
            <div className="mb-2 flex items-center justify-between">
              <h3 className="text-xs font-semibold uppercase tracking-wide text-slate-500">People with access</h3>
              <span className="font-mono text-xs text-slate-400">{recipients.length.toString().padStart(2, '0')}</span>
            </div>
            {loading ? (
              <div className="flex items-center gap-2 py-4 text-sm text-slate-500"><Loader2 size={16} className="animate-spin" />Loading access list…</div>
            ) : recipients.length === 0 ? (
              <div className="rounded-lg border border-dashed border-slate-300 px-4 py-5 text-center text-sm text-slate-500">
                No one else has access yet.
              </div>
            ) : (
              <ul className="divide-y divide-slate-100 rounded-lg border border-slate-200">
                {recipients.map((recipient) => (
                  <li key={recipient.user} className="flex items-center justify-between gap-3 px-4 py-3">
                    <div className="min-w-0">
                      <p className="truncate text-sm font-medium text-slate-900">{recipient.login || recipient.user}</p>
                      <p className="text-xs text-slate-500">Read-only · AI analysis</p>
                    </div>
                    {confirming === recipient.user ? (
                      <div className="flex shrink-0 items-center gap-2">
                        <button type="button" onClick={() => setConfirming(null)} className="text-xs text-slate-600 hover:text-slate-900">Keep</button>
                        <button type="button" onClick={() => void removeRecipient(recipient.user)} disabled={revoking === recipient.user}
                          className="text-xs font-medium text-red-700 hover:text-red-900 disabled:opacity-50">
                          {revoking === recipient.user ? 'Revoking…' : 'Revoke'}
                        </button>
                      </div>
                    ) : (
                      <button type="button" onClick={() => setConfirming(recipient.user)}
                        aria-label={`Revoke access for ${recipient.login || recipient.user}`}
                        className="rounded-md p-2 text-slate-400 hover:bg-red-50 hover:text-red-700">
                        <Trash2 size={16} />
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            )}
          </div>
          {error && <p role="alert" className="rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800">{error}</p>}
        </div>

        <footer className="flex justify-end border-t border-slate-200 bg-slate-50 px-6 py-4">
          <button type="button" onClick={onClose}
            className="rounded-md border border-slate-300 bg-white px-4 py-2 text-sm font-medium text-slate-700 hover:bg-slate-50">
            Done
          </button>
        </footer>
      </section>
    </div>
  );
}

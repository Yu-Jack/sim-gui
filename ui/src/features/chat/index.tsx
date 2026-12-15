import { useEffect, useRef, useState } from 'react';
import { Check, Copy, Loader2, Maximize2, MessageSquare, MessageSquarePlus, Minimize2, Send, Square, Trash2, X } from 'lucide-react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { createChatSession, deleteChatSession, getChatScope, getServerCapabilities, sendChatMessage } from '../../api';
import type { ChatEvidence } from '../../api/chat';

interface Message {
  role: 'user' | 'assistant';
  text: string;
  evidence?: ChatEvidence[];
}

interface SavedChat {
  id: string;
  messages: Message[];
  busy: boolean;
  updatedAt: number;
}

// The server closes idle sessions after 30 minutes, so older saved chats are stale.
const SAVED_CHAT_TTL_MS = 30 * 60 * 1000;
const MAX_CHAT_MESSAGE_BYTES = 32 * 1024;
const INTERRUPTED = 'Conversation interrupted. Start a new conversation to continue.';

function loadSavedChat(storageKey: string): SavedChat | null {
  try {
    const raw = localStorage.getItem(storageKey);
    if (!raw) return null;
    const saved: SavedChat = JSON.parse(raw);
    if (typeof saved.id !== 'string' || !Array.isArray(saved.messages) || Date.now() - saved.updatedAt > SAVED_CHAT_TTL_MS) {
      localStorage.removeItem(storageKey);
      return null;
    }
    return saved;
  } catch {
    return null;
  }
}

function saveChat(storageKey: string, saved: SavedChat | null) {
  try {
    if (saved) localStorage.setItem(storageKey, JSON.stringify(saved));
    else localStorage.removeItem(storageKey);
  } catch (err) {
    console.error('Failed to save chat', err);
  }
}

function evidenceLink(source: ChatEvidence, pathname: string): string | null {
  const modules: Record<string, string> = {
    sim_diagnostics_overview: 'overview',
    sim_diagnostics_storage: 'storage',
    sim_diagnostics_upgrade: 'upgrade',
    sim_diagnostics_network: 'network',
    sim_diagnostics_drain: 'drain',
    sim_diagnostics_vm: 'vm',
  };
  const module = modules[source.tool];
  if (!module || !source.workspace || !source.versionID) return null;
  if (module === 'vm' && (!source.namespace || !source.vmName)) return null;
  const workspace = encodeURIComponent(source.workspace);
  const scoped = pathname.startsWith('/admin/') || pathname.startsWith('/shared/');
  if (scoped && !pathname.endsWith(`/workspaces/${workspace}`)) return null;
  const base = scoped ? pathname : `/workspaces/${workspace}`;
  const params = new URLSearchParams({ tab: 'diagnostics', module, version: source.versionID });
  if (module === 'vm' && source.namespace && source.vmName) {
    params.set('ns', source.namespace);
    params.set('vm', source.vmName);
  }
  if (module === 'drain' && source.node) params.set('node', source.node);
  return `${base}?${params.toString()}`;
}

export function Chat({ pathname }: { pathname: string }) {
  const scope = getChatScope(pathname);
  const [saved] = useState(() => loadSavedChat(scope.storageKey));
  // A request that was still running when the page closed ended the server session.
  const interrupted = saved?.busy ?? false;
  const [enabled, setEnabled] = useState(false);
  const [open, setOpen] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [messages, setMessages] = useState<Message[]>(saved?.messages ?? []);
  const [input, setInput] = useState('');
  const [referenceAttached, setReferenceAttached] = useState(false);
  const [copiedIndex, setCopiedIndex] = useState<number | null>(null);
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState('');
  const [error, setError] = useState(interrupted ? INTERRUPTED : '');
  const session = useRef<string | null>(interrupted ? null : saved?.id ?? null);
  const lastActivity = useRef(saved?.updatedAt ?? 0);
  const busySaved = useRef(false);
  const controller = useRef<AbortController | null>(null);
  const scroll = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let active = true;
    getServerCapabilities().then((capabilities) => {
      if (active) setEnabled(capabilities.runtime === 'kubernetes' && capabilities.aiChat);
    }).catch((err: unknown) => console.error('Failed to load chat capabilities', err));
    return () => { active = false; };
  }, []);

  useEffect(() => {
    if (scroll.current) scroll.current.scrollTop = scroll.current.scrollHeight;
  }, [messages, status]);

  useEffect(() => {
    if (!expanded) return;
    const collapse = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setExpanded(false);
    };
    window.addEventListener('keydown', collapse);
    return () => window.removeEventListener('keydown', collapse);
  }, [expanded]);

  useEffect(() => {
    if (interrupted && saved) {
      // Delete the dead session so it does not count against the per-user limit.
      void deleteChatSession(saved.id, scope.apiBase).catch((err: unknown) => console.error('Failed to close chat session', err));
    }
  }, [interrupted, saved, scope.apiBase]);

  useEffect(() => {
    // While a reply streams, the busy marker saved at its start is enough.
    if (busy && busySaved.current) return;
    busySaved.current = busy;
    const id = session.current;
    if (id && messages.length > 0) saveChat(scope.storageKey, { id, messages, busy, updatedAt: lastActivity.current });
    else if (!busy) saveChat(scope.storageKey, null);
  }, [messages, busy, scope.storageKey]);

  useEffect(() => () => {
    controller.current?.abort();
    if (scope.apiBase !== '/api') {
      const id = session.current;
      session.current = null;
      saveChat(scope.storageKey, null);
      if (id) void deleteChatSession(id, scope.apiBase).catch((err: unknown) => console.error('Failed to close scoped chat session', err));
    }
  }, [scope.apiBase, scope.storageKey]);

  function closeSession() {
    controller.current?.abort();
    controller.current = null;
    const id = session.current;
    session.current = null;
    if (id) void deleteChatSession(id, scope.apiBase).catch((err: unknown) => console.error('Failed to close chat session', err));
  }

  function submitOnEnter(event: React.KeyboardEvent<HTMLTextAreaElement>) {
    // Enter sends; Shift+Enter inserts a newline. Ignore Enter that confirms IME composition.
    if (event.key !== 'Enter' || event.shiftKey || event.nativeEvent.isComposing) return;
    event.preventDefault();
    event.currentTarget.form?.requestSubmit();
  }

  async function submit(event: React.FormEvent) {
    event.preventDefault();
    const text = input.trim();
    if (!text || busy) return;
    const promptText = scope.promptContext ? `${scope.promptContext}\n\nUser question: ${text}` : text;
    if (new TextEncoder().encode(JSON.stringify({ text: promptText })).byteLength > MAX_CHAT_MESSAGE_BYTES) {
      setError('Message (including the reference) exceeds the 32 KiB limit. Shorten the question or reference.');
      return;
    }
    const abort = new AbortController();
    controller.current = abort;
    lastActivity.current = Date.now();
    setInput('');
    setReferenceAttached(false);
    setCopiedIndex(null);
    setError('');
    setBusy(true);
    setStatus('Connecting...');
    setMessages((old) => [...(session.current ? old : []), { role: 'user', text }, { role: 'assistant', text: '' }]);
    try {
      const id = session.current ?? await createChatSession(abort.signal, scope.apiBase);
      if (controller.current !== abort) {
        void deleteChatSession(id, scope.apiBase).catch((err: unknown) => console.error('Failed to close chat session', err));
        return;
      }
      session.current = id;
      setStatus('Thinking...');
      await sendChatMessage(id, promptText, abort.signal, (message) => {
        if (controller.current !== abort) return;
        if (message.type === 'delta') {
          setStatus('');
          setMessages((old) => old.map((item, index) =>
            index === old.length - 1 ? { ...item, text: item.text + message.text } : item));
        } else if (message.type === 'tool') {
          setStatus(`Running ${message.name}...`);
        } else if (message.type === 'evidence') {
          setMessages((old) => old.map((item, index) =>
            index === old.length - 1 ? { ...item, evidence: [...(item.evidence ?? []), message.evidence] } : item));
        }
      }, scope.apiBase);
    } catch (err) {
      if (controller.current !== abort) return;
      const cancelled = abort.signal.aborted;
      closeSession();
      setError(cancelled
        ? 'Conversation stopped. Start a new conversation to continue.'
        : `${err instanceof Error ? err.message : 'Chat request failed'}. Start a new conversation to continue.`);
    } finally {
      if (controller.current === abort || controller.current === null) {
        lastActivity.current = Date.now();
        controller.current = null;
        setStatus('');
        setBusy(false);
      }
    }
  }

  function clearConversation() {
    closeSession();
    saveChat(scope.storageKey, null);
    setMessages([]);
    setError('');
    setInput('');
    setReferenceAttached(false);
    setCopiedIndex(null);
    setBusy(false);
    setStatus('');
  }

  async function copyReply(text: string, index: number) {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedIndex(index);
      setError('');
    } catch (err) {
      console.error('Failed to copy assistant reply', err);
      setError('Could not copy the reply. Check the browser clipboard permissions.');
    }
  }

  function startNewChatWithReference(text: string) {
    clearConversation();
    setReferenceAttached(true);
    setInput(`\n\n---\nreference: previous conversation\n${text}`);
    setOpen(true);
    requestAnimationFrame(() => {
      const textarea = document.getElementById('chat-input');
      if (textarea instanceof HTMLTextAreaElement) {
        textarea.focus();
        textarea.setSelectionRange(0, 0);
      }
    });
  }

  function closeWindow() {
    setOpen(false);
    setExpanded(false);
  }

  if (!enabled) return null;
  return (
    <div
      className={expanded && open ? 'fixed inset-0 z-50 flex justify-end bg-black/50' : 'fixed bottom-4 right-4 z-40'}
      onClick={expanded && open ? () => setExpanded(false) : undefined}
    >
      {!open ? (
        <button type="button" onClick={() => setOpen(true)}
          className="flex items-center gap-2 rounded-lg bg-blue-600 px-4 py-3 text-sm font-medium text-white shadow-lg hover:bg-blue-700">
          <MessageSquare size={18} /> AI Assistant
        </button>
      ) : (
        <section
          aria-label="AI Assistant"
          onClick={(event) => event.stopPropagation()}
          className={expanded
            ? 'flex h-full w-full max-w-5xl flex-col bg-white shadow-2xl'
            : 'flex h-[min(36rem,calc(100vh-2rem))] w-[min(26rem,calc(100vw-2rem))] flex-col overflow-hidden rounded-lg border border-gray-200 bg-white shadow-xl'}>
          <div className="flex items-center justify-between border-b border-gray-200 px-4 py-3">
            <div>
              <h2 className="text-sm font-semibold text-gray-900">AI Assistant</h2>
              <p className="text-xs text-gray-500">
                {scope.promptContext ? 'Scoped read-only analysis · ' : 'Read-only diagnostics · '}
                Saved in this browser for 30 minutes
              </p>
            </div>
            <div className="flex items-center gap-1">
              <button type="button" onClick={() => setExpanded((value) => !value)}
                aria-label={expanded ? 'Shrink chat' : 'Expand chat'} title={expanded ? 'Shrink' : 'Expand'}
                className="rounded p-1 text-gray-500 hover:bg-gray-100">
                {expanded ? <Minimize2 size={18} /> : <Maximize2 size={18} />}
              </button>
              <button type="button" onClick={clearConversation} aria-label="Clear conversation" title="Clear conversation"
                className="rounded p-1 text-gray-500 hover:bg-gray-100">
                <Trash2 size={18} />
              </button>
              <button type="button" onClick={closeWindow} aria-label="Close chat" title="Close (keeps the conversation)"
                className="rounded p-1 text-gray-500 hover:bg-gray-100">
                <X size={18} />
              </button>
            </div>
          </div>
          <div ref={scroll} role="log" aria-live="polite" className="flex-1 space-y-3 overflow-y-auto bg-gray-50 p-4">
            {messages.length === 0 && <p className="text-sm text-gray-500">
              {scope.promptContext ? 'Ask about this workspace or a diagnostic finding.' : 'Ask about your workspaces or a diagnostic finding.'}
            </p>}
            {messages.map((message, index) => {
              const isStreaming = busy && index === messages.length - 1;
              return (
                <div key={index} className={`break-words rounded-lg px-3 py-2 text-sm ${message.role === 'user' ? 'ml-8 whitespace-pre-wrap bg-blue-600 text-white' : 'mr-8 border border-gray-200 bg-white text-gray-800'}`}>
                  {message.role === 'assistant'
                    ? message.text
                      ? <div className="chat-markdown"><ReactMarkdown remarkPlugins={[remarkGfm]}>{message.text}</ReactMarkdown></div>
                      : isStreaming ? '...' : ''
                    : message.text}
                  {message.role === 'assistant' && message.evidence && message.evidence.length > 0 && (
                    <details className="mt-3 rounded border border-slate-200 bg-slate-50 p-2 text-xs text-slate-700">
                      <summary className="cursor-pointer font-semibold">Evidence sources ({message.evidence.length})</summary>
                      <p className="mt-2 text-slate-500">Tool calls during this reply. Source identifiers are saved in this browser with the conversation; a reference does not guarantee a claim is correct.</p>
                      <ul className="mt-2 space-y-2">
                        {message.evidence.map((source) => (
                          <li key={source.id} className="break-words border-t border-slate-200 pt-2">
                            <span className="font-mono font-semibold">{source.id}</span>{' · '}{source.tool}
                            {source.workspace && <> · workspace: {source.workspace}</>}
                            {source.versionID && <> · version: {source.versionID}</>}
                            {source.versionIDs && source.versionIDs.length > 0 && <> · versions: {source.versionIDs.join(', ')}</>}
                            {source.namespace && <> · namespace: {source.namespace}</>}
                            {source.vmName && <> · VM: {source.vmName}</>}
                            {source.podName && <> · Pod: {source.podName}</>}
                            {source.node && <> · node: {source.node}</>}
                            {source.resourceType && <> · resource type: {source.resourceType}</>}
                            {source.resourceName && <> · resource: {source.resourceName}</>}
                            {source.error && <span className="ml-1 font-semibold text-red-700">Failed</span>}
                            {source.truncated && <span className="ml-1 font-semibold text-amber-700">Result truncated by chat</span>}
                            {evidenceLink(source, pathname) && (
                              <a href={evidenceLink(source, pathname) ?? undefined} target="_blank" rel="noopener noreferrer"
                                className="mt-1 block font-medium text-blue-700 underline">
                                Open diagnostic (runs again; results may differ)
                              </a>
                            )}
                          </li>
                        ))}
                      </ul>
                    </details>
                  )}
                  {message.role === 'assistant' && message.text && !isStreaming && (
                    <div className="mt-2 flex flex-wrap items-center justify-end gap-2 border-t border-gray-100 pt-2">
                      <button type="button" onClick={() => void copyReply(message.text, index)}
                        aria-label={copiedIndex === index ? 'Reply copied' : 'Copy reply'} title="Copy reply"
                        className="flex items-center gap-1 rounded px-2 py-1 text-xs text-gray-500 hover:bg-gray-100 hover:text-gray-800">
                        {copiedIndex === index ? <Check size={14} /> : <Copy size={14} />}
                        {copiedIndex === index ? 'Copied' : 'Copy'}
                      </button>
                      {index === messages.length - 1 && (
                        <button type="button" onClick={() => startNewChatWithReference(message.text)}
                          aria-label="Start a new chat using this reply as reference" title="Start a new chat with this reply"
                          className="flex items-center gap-1 rounded px-2 py-1 text-xs text-blue-700 hover:bg-blue-50">
                          <MessageSquarePlus size={14} /> Continue in new chat
                        </button>
                      )}
                    </div>
                  )}
                </div>
              );
            })}
            {status && <p className="flex items-center gap-2 text-xs text-gray-500"><Loader2 size={14} className="animate-spin" />{status}</p>}
            {error && <p role="alert" className="rounded border border-red-200 bg-red-50 p-2 text-sm text-red-700">{error}</p>}
          </div>
          <form onSubmit={submit} className="border-t border-gray-200 p-3">
            <p className="mb-2 text-xs text-gray-500">Questions and tool results are sent to the configured AI provider. Review sensitive information before sending.</p>
            {referenceAttached && (
              <p className="mb-2 text-xs text-blue-700">The previous reply is attached as a reference. Enter your new question at the top.</p>
            )}
            <label htmlFor="chat-input" className="sr-only">Message</label>
            <textarea id="chat-input" value={input} onChange={(event) => {
              setInput(event.target.value);
              setError('');
            }} onKeyDown={submitOnEnter} disabled={busy}
              maxLength={referenceAttached ? undefined : 16000} rows={2} placeholder={referenceAttached
                ? 'Enter your new question at the top; the previous reply is attached below'
                : 'Ask a diagnostic question... (Enter to send, Shift+Enter for a new line)'}
              className="w-full resize-none rounded-md border border-gray-300 p-2 text-sm focus:border-blue-500 focus:outline-none focus:ring-1 focus:ring-blue-500 disabled:bg-gray-50" />
            <div className="mt-2 flex justify-end">
              {busy ? (
                <button type="button" onClick={() => {
                  closeSession();
                  setBusy(false);
                  setStatus('');
                  setError('Conversation stopped. Start a new conversation to continue.');
                }} className="flex items-center gap-1 rounded bg-gray-600 px-3 py-2 text-sm text-white hover:bg-gray-700">
                  <Square size={14} /> Stop
                </button>
              ) : (
                <button type="submit" disabled={!input.trim()} className="flex items-center gap-1 rounded bg-blue-600 px-3 py-2 text-sm text-white hover:bg-blue-700 disabled:opacity-50">
                  <Send size={14} /> Send
                </button>
              )}
            </div>
          </form>
        </section>
      )}
    </div>
  );
}

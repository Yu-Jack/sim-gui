import { useEffect, useRef, useState } from 'react';
import { Loader2, Maximize2, MessageSquare, Minimize2, Send, Square, Trash2, X } from 'lucide-react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { createChatSession, deleteChatSession, getServerCapabilities, sendChatMessage } from '../../api';

interface Message {
  role: 'user' | 'assistant';
  text: string;
}

interface SavedChat {
  id: string;
  messages: Message[];
  busy: boolean;
  updatedAt: number;
}

const STORAGE_KEY = 'sim-gui:chat';
// The server closes idle sessions after 30 minutes, so older saved chats are stale.
const SAVED_CHAT_TTL_MS = 30 * 60 * 1000;
const INTERRUPTED = 'Conversation interrupted. Start a new conversation to continue.';

function loadSavedChat(): SavedChat | null {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return null;
    const saved: SavedChat = JSON.parse(raw);
    if (typeof saved.id !== 'string' || !Array.isArray(saved.messages) || Date.now() - saved.updatedAt > SAVED_CHAT_TTL_MS) {
      localStorage.removeItem(STORAGE_KEY);
      return null;
    }
    return saved;
  } catch {
    return null;
  }
}

function saveChat(saved: SavedChat | null) {
  try {
    if (saved) localStorage.setItem(STORAGE_KEY, JSON.stringify(saved));
    else localStorage.removeItem(STORAGE_KEY);
  } catch (err) {
    console.error('Failed to save chat', err);
  }
}

export function Chat() {
  const [saved] = useState(loadSavedChat);
  // A request that was still running when the page closed ended the server session.
  const interrupted = saved?.busy ?? false;
  const [enabled, setEnabled] = useState(false);
  const [open, setOpen] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [messages, setMessages] = useState<Message[]>(saved?.messages ?? []);
  const [input, setInput] = useState('');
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
      void deleteChatSession(saved.id).catch((err: unknown) => console.error('Failed to close chat session', err));
    }
  }, [interrupted, saved]);

  useEffect(() => {
    // While a reply streams, the busy marker saved at its start is enough.
    if (busy && busySaved.current) return;
    busySaved.current = busy;
    const id = session.current;
    if (id && messages.length > 0) saveChat({ id, messages, busy, updatedAt: lastActivity.current });
    else if (!busy) saveChat(null);
  }, [messages, busy]);

  useEffect(() => () => controller.current?.abort(), []);

  function closeSession() {
    controller.current?.abort();
    controller.current = null;
    const id = session.current;
    session.current = null;
    if (id) void deleteChatSession(id).catch((err: unknown) => console.error('Failed to close chat session', err));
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
    const abort = new AbortController();
    controller.current = abort;
    lastActivity.current = Date.now();
    setInput('');
    setError('');
    setBusy(true);
    setStatus('Connecting...');
    setMessages((old) => [...(session.current ? old : []), { role: 'user', text }, { role: 'assistant', text: '' }]);
    try {
      const id = session.current ?? await createChatSession(abort.signal);
      if (controller.current !== abort) {
        void deleteChatSession(id).catch((err: unknown) => console.error('Failed to close chat session', err));
        return;
      }
      session.current = id;
      setStatus('Thinking...');
      await sendChatMessage(id, text, abort.signal, (message) => {
        if (controller.current !== abort) return;
        if (message.type === 'delta') {
          setStatus('');
          setMessages((old) => old.map((item, index) =>
            index === old.length - 1 ? { ...item, text: item.text + message.text } : item));
        } else if (message.type === 'tool') {
          setStatus(`Running ${message.name}...`);
        }
      });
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
    saveChat(null);
    setMessages([]);
    setError('');
    setInput('');
    setBusy(false);
    setStatus('');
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
              <p className="text-xs text-gray-500">Read-only diagnostics · Saved in this browser for 30 minutes</p>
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
            {messages.length === 0 && <p className="text-sm text-gray-500">Ask about your workspaces or a diagnostic finding.</p>}
            {messages.map((message, index) => (
              <div key={index} className={`break-words rounded-lg px-3 py-2 text-sm ${message.role === 'user' ? 'ml-8 whitespace-pre-wrap bg-blue-600 text-white' : 'mr-8 border border-gray-200 bg-white text-gray-800'}`}>
                {message.role === 'assistant'
                  ? message.text
                    ? <div className="chat-markdown"><ReactMarkdown remarkPlugins={[remarkGfm]}>{message.text}</ReactMarkdown></div>
                    : busy && index === messages.length - 1 ? '...' : ''
                  : message.text}
              </div>
            ))}
            {status && <p className="flex items-center gap-2 text-xs text-gray-500"><Loader2 size={14} className="animate-spin" />{status}</p>}
            {error && <p role="alert" className="rounded border border-red-200 bg-red-50 p-2 text-sm text-red-700">{error}</p>}
          </div>
          <form onSubmit={submit} className="border-t border-gray-200 p-3">
            <label htmlFor="chat-input" className="sr-only">Message</label>
            <textarea id="chat-input" value={input} onChange={(event) => setInput(event.target.value)} onKeyDown={submitOnEnter} disabled={busy}
              maxLength={16000} rows={2} placeholder="Ask a diagnostic question... (Enter to send, Shift+Enter for a new line)"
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

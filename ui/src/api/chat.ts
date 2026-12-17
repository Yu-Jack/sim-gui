import { API_BASE } from './http';

export interface ChatEvidence {
  id: string;
  tool: string;
  workspace?: string;
  versionID?: string;
  versionIDs?: string[];
  namespace?: string;
  vmName?: string;
  podName?: string;
  node?: string;
  resourceType?: string;
  resourceName?: string;
  error?: boolean;
  truncated?: boolean;
}

export type ChatEvent =
  | { type: 'delta'; text: string }
  | { type: 'tool'; name: string }
  | { type: 'evidence'; evidence: ChatEvidence }
  | { type: 'done' }
  | { type: 'error'; message: string };

export interface ChatScope {
  apiBase: string;
  storageKey: string;
  promptContext: string;
}

export class ChatSessionExpiredError extends Error {
  constructor() {
    super('The conversation has expired');
  }
}

export class ChatSessionLimitError extends Error {
  constructor() {
    super('Conversation limit reached; start a new conversation');
  }
}

function decodeSegment(value: string): string {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

export function getChatScope(pathname: string): ChatScope {
  const adminMatch = pathname.match(/^\/admin\/users\/([^/]+)\/workspaces\/([^/]+)(?:\/|$)/);
  if (adminMatch) {
    const owner = decodeSegment(adminMatch[1]);
    const workspace = decodeSegment(adminMatch[2]);
    const apiBase = `/api/admin/users/${encodeURIComponent(owner)}/workspaces/${encodeURIComponent(workspace)}`;
    return {
      apiBase,
      storageKey: `sim-gui:chat:admin:${owner}:${workspace}`,
      promptContext: `You are assisting an administrator in read-only view of workspace "${workspace}" owned by GitHub user ${owner}. Analyze only this workspace. Do not suggest making changes or exporting credentials.`,
    };
  }
  const sharedMatch = pathname.match(/^\/shared\/([^/]+)\/workspaces\/([^/]+)(?:\/|$)/);
  if (sharedMatch) {
    const owner = decodeSegment(sharedMatch[1]);
    const workspace = decodeSegment(sharedMatch[2]);
    const apiBase = `/api/shared/users/${encodeURIComponent(owner)}/workspaces/${encodeURIComponent(workspace)}`;
    return {
      apiBase,
      storageKey: `sim-gui:chat:shared:${owner}:${workspace}`,
      promptContext: `You are assisting a user in read-only view of workspace "${workspace}" owned by GitHub user ${owner}. Analyze only this shared workspace. Do not suggest making changes or exporting credentials.`,
    };
  }
  return { apiBase: '/api', storageKey: 'sim-gui:chat', promptContext: '' };
}

async function checkResponse(response: Response): Promise<void> {
  if (!response.ok) {
    const message = await response.text();
    if (response.status === 400 && message.trim() === 'conversation limit reached; start a new conversation') {
      throw new ChatSessionLimitError();
    }
    throw new Error(message.trim() || `Request failed (${response.status})`);
  }
}

export async function createChatSession(signal: AbortSignal, apiBase = API_BASE): Promise<string> {
  const response = await fetch(`${apiBase}/chat/sessions`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}', signal,
  });
  await checkResponse(response);
  const result: { id: string } = await response.json();
  return result.id;
}

export async function deleteChatSession(id: string, apiBase = API_BASE): Promise<void> {
  const response = await fetch(`${apiBase}/chat/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
  if (response.status !== 404) await checkResponse(response);
}

export async function sendChatMessage(
  id: string, text: string, signal: AbortSignal, onEvent: (event: ChatEvent) => void,
  apiBase = API_BASE,
): Promise<void> {
  const response = await fetch(`${apiBase}/chat/sessions/${encodeURIComponent(id)}/messages`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text }), signal,
  });
  if (response.status === 404) throw new ChatSessionExpiredError();
  await checkResponse(response);
  if (!response.body) throw new Error('Chat streaming is unavailable');
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = '';
  let completed = false;
  try {
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      let end = buffer.indexOf('\n\n');
      while (end !== -1) {
        const frame = buffer.slice(0, end);
        buffer = buffer.slice(end + 2);
        for (const line of frame.split('\n')) {
          if (!line.startsWith('data: ')) continue;
          const event: ChatEvent = JSON.parse(line.slice(6));
          onEvent(event);
          if (event.type === 'error') throw new Error(event.message);
          if (event.type === 'done') completed = true;
        }
        end = buffer.indexOf('\n\n');
      }
    }
    if (!completed) throw new Error('The assistant connection ended unexpectedly');
  } finally {
    reader.releaseLock();
  }
}

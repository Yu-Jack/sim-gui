import { API_BASE } from './http';

export type ChatEvent =
  | { type: 'delta'; text: string }
  | { type: 'tool'; name: string }
  | { type: 'done' }
  | { type: 'error'; message: string };

async function checkResponse(response: Response): Promise<void> {
  if (!response.ok) {
    const message = await response.text();
    throw new Error(message.trim() || `Request failed (${response.status})`);
  }
}

export async function createChatSession(signal: AbortSignal): Promise<string> {
  const response = await fetch(`${API_BASE}/chat/sessions`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}', signal,
  });
  await checkResponse(response);
  const result: { id: string } = await response.json();
  return result.id;
}

export async function deleteChatSession(id: string): Promise<void> {
  const response = await fetch(`${API_BASE}/chat/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
  if (response.status !== 404) await checkResponse(response);
}

export async function sendChatMessage(
  id: string, text: string, signal: AbortSignal, onEvent: (event: ChatEvent) => void,
): Promise<void> {
  const response = await fetch(`${API_BASE}/chat/sessions/${encodeURIComponent(id)}/messages`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ text }), signal,
  });
  if (response.status === 404) throw new Error('The conversation has expired');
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

const json = (value) => Response.json(value);
if (process.env.PI_TEST_TTY === '1') {
  Object.defineProperty(process.stdin, 'isTTY', { value: true });
  Object.defineProperty(process.stdout, 'isTTY', { value: true });
}
globalThis.fetch = async (input, init) => {
  const url = new URL(input instanceof Request ? input.url : input);
  if (url.hostname === 'github.com' && url.pathname === '/login/device/code') {
    return json({ device_code: 'fake-device', user_code: 'FAKE-CODE', verification_uri: 'https://github.com/login/device', interval: 1, expires_in: 30 });
  }
  if (url.hostname === 'github.com' && url.pathname === '/login/oauth/access_token') {
    return json({ access_token: 'fake-refresh' });
  }
  if (url.hostname === 'api.github.com' && url.pathname === '/copilot_internal/v2/token') {
    return json({ token: 'fake-access', expires_at: Math.floor(Date.now() / 1000) + 3600 });
  }
  if (url.hostname === 'api.individual.githubcopilot.com' && url.pathname === '/models') {
    return json({ data: [{ id: 'gemini-3.8-flash', model_picker_enabled: true, policy: { state: 'enabled' }, capabilities: { type: 'chat', supports: { tool_calls: true } } }] });
  }
  if (url.hostname === 'api.individual.githubcopilot.com' && url.pathname === '/chat/completions') {
    const request = input instanceof Request ? input : new Request(input, init);
    if (request.headers.get('authorization') !== 'Bearer fake-access') throw new Error('Missing refreshed credential');
    const body = await request.json();
    if (body.model !== 'gemini-3.8-flash') throw new Error('Unexpected model');
    const chunk = (delta, finish_reason) => `data: ${JSON.stringify({
      id: 'fake', object: 'chat.completion.chunk', created: 1, model: body.model,
      choices: [{ index: 0, delta, finish_reason }],
    })}\n\n`;
    if (!body.messages.some((message) => message.role === 'tool')) {
      if (body.tools?.[0]?.function?.name !== 'sim_list_workspaces') throw new Error('Missing read-only tool');
      return new Response(chunk({ role: 'assistant', tool_calls: [{ index: 0, id: 'fake-call', type: 'function', function: { name: 'sim_list_workspaces', arguments: '{}' } }] }, null) +
        chunk({}, 'tool_calls') + 'data: [DONE]\n\n', { headers: { 'content-type': 'text/event-stream' } });
    }
    return new Response(chunk({ role: 'assistant', content: 'Synthetic answer.' }, null) +
      chunk({}, 'stop') + 'data: [DONE]\n\n', { headers: { 'content-type': 'text/event-stream' } });
  }
  throw new Error(`Unexpected network request: ${url.origin}${url.pathname}`);
};
if (process.env.PI_TEST_TTY === '1') {
  const mockedFetch = globalThis.fetch;
  // Pi's CLI installs its own fetch during startup; keep the test offline.
  Object.defineProperty(globalThis, 'fetch', { configurable: true, get: () => mockedFetch, set: () => {} });
}

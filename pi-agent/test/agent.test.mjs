import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import http from 'node:http';
import { once } from 'node:events';
import { test } from 'node:test';
import WebSocket from 'ws';

test('invalid Copilot configuration fails before accepting connections', () => {
  for (const [overrides, message] of [
    [{ PI_PROVIDER: 'unknown', PI_MODEL: 'example' }, /PI_PROVIDER must be/],
    [{ PI_PROVIDER: 'github-copilot', PI_MODEL: 'example', PI_AUTH_PATH: 'relative' }, /PI_AUTH_PATH must be an absolute path/],
  ]) {
    const result = spawnSync(process.execPath, ['dist/server.js'], {
      env: { ...process.env, PI_OFFLINE: '1', ...overrides }, encoding: 'utf8',
    });
    assert.notEqual(result.status, 0);
    assert.match(result.stderr, message);
  }
});

test('Pi runs a tool call and retains an in-memory conversation', { timeout: 30000 }, async (t) => {
  let requests = 0;
  const model = http.createServer(async (req, res) => {
    let data = '';
    for await (const chunk of req) data += chunk;
    const body = JSON.parse(data);
    requests++;
    if (requests === 4) {
      res.writeHead(503, { 'Content-Type': 'application/json' });
      res.end(JSON.stringify({ error: { message: 'Model unavailable' } }));
      return;
    }
    res.writeHead(200, { 'Content-Type': 'text/event-stream' });
    const send = (delta, finish = null) => res.write(`data: ${JSON.stringify({
      id: 'example', object: 'chat.completion.chunk', created: 1, model: 'example',
      choices: [{ index: 0, delta, finish_reason: finish }],
    })}\n\n`);
    if (requests === 1 || requests >= 5) {
      assert.equal(body.tools[0].function.name, 'sim_list_workspaces');
      assert.equal(body.tools.length, 1);
      send({ role: 'assistant', tool_calls: [{ index: 0, id: `call-${requests}`, type: 'function', function: { name: 'sim_list_workspaces', arguments: '{}' } }] });
      send({}, 'tool_calls');
    } else {
      assert.ok(body.messages.some((message) => message.role === 'tool'));
      send({ role: 'assistant', content: 'No workspaces.' });
      send({}, 'stop');
    }
    res.end('data: [DONE]\n\n');
  });

  model.listen(0, '127.0.0.1');
  await once(model, 'listening');
  t.after(() => model.close());
  const address = model.address();
  assert.ok(address && typeof address === 'object');
  const child = spawn(process.execPath, ['dist/server.js'], {
    env: { ...process.env, PI_OFFLINE: '1', PI_MODEL: 'example', PI_OLLAMA_URL: `http://127.0.0.1:${address.port}/v1` },
    stdio: ['ignore', 'pipe', 'pipe'],
  });
  t.after(() => child.kill('SIGTERM'));
  let stderr = '';
  child.stderr.on('data', (data) => { stderr += data; });
  await Promise.race([
    new Promise((resolve) => {
      let output = '';
      child.stdout.on('data', (data) => {
        output += data;
        if (output.includes('Pi sidecar listening')) resolve();
      });
    }),
    once(child, 'exit').then(() => { throw new Error(`sidecar exited: ${stderr}`); }),
  ]);
  let socket = new WebSocket('ws://127.0.0.1:8765');
  await once(socket, 'open');
  t.after(() => socket.close());
  const messages = [];
  socket.on('message', (data) => messages.push(JSON.parse(data.toString())));
  async function next() {
    for (let i = 0; i < 100; i++) {
      if (messages.length) return messages.shift();
      await new Promise((resolve) => setTimeout(resolve, 20));
    }
    throw new Error(`timed out waiting for sidecar; stderr: ${stderr}`);
  }
  socket.send(JSON.stringify({
    type: 'init',
    tools: [{ name: 'sim_list_workspaces', description: 'List workspaces', inputSchema: { type: 'object', properties: {} } }],
  }));
  assert.equal((await next()).type, 'ready');
  socket.send(JSON.stringify({ type: 'prompt', text: 'List workspaces' }));
  const call = await next();
  assert.equal(call.type, 'tool_call');
  assert.equal(call.name, 'sim_list_workspaces');
  socket.send(JSON.stringify({ type: 'tool_result', id: call.id, text: 'No workspaces found.' }));
  assert.deepEqual(await next(), { type: 'delta', text: 'No workspaces.' });
  const completed = await next();
  assert.equal(completed.type, 'done');
  assert.ok(completed.history.some((entry) => entry.type === 'message' && entry.message.role === 'toolResult'));
  socket.close();
  await once(socket, 'close');
  socket = new WebSocket('ws://127.0.0.1:8765');
  await once(socket, 'open');
  socket.on('message', (data) => messages.push(JSON.parse(data.toString())));
  socket.send(JSON.stringify({
    type: 'init', history: completed.history,
    tools: [{ name: 'sim_list_workspaces', description: 'List workspaces', inputSchema: { type: 'object', properties: {} } }],
  }));
  assert.equal((await next()).type, 'ready');
  socket.send(JSON.stringify({ type: 'prompt', text: 'Explain again' }));
  assert.deepEqual(await next(), { type: 'delta', text: 'No workspaces.' });
  assert.equal((await next()).type, 'done');
  socket.send(JSON.stringify({ type: 'prompt', text: 'One more question' }));
  const error = await next();
  assert.equal(error.type, 'error');
  assert.ok(error.message);
  socket.send(JSON.stringify({ type: 'prompt', text: 'Run repeated tool calls' }));
  for (let i = 0; i < 100; i++) {
    const toolCall = await next();
    assert.equal(toolCall.type, 'tool_call');
    socket.send(JSON.stringify({ type: 'tool_result', id: toolCall.id, text: 'No workspaces found.' }));
  }
  const toolLimitError = await next();
  assert.equal(toolLimitError.type, 'error');
  assert.equal(toolLimitError.message, 'Tool call limit reached');
  child.kill('SIGTERM');
  await once(child, 'exit');
});

import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import http from 'node:http';
import { once } from 'node:events';
import { mkdtemp, readFile, rm, stat, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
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
    if (requests === 1) {
      assert.equal(body.tools[0].function.name, 'sim_list_workspaces');
      assert.equal(body.tools.length, 1);
      send({ role: 'assistant', tool_calls: [{ index: 0, id: 'call-1', type: 'function', function: { name: 'sim_list_workspaces', arguments: '{}' } }] });
      send({}, 'tool_calls');
    } else {
      assert.ok(body.messages.some((message) => message.role === 'tool'));
      send({ role: 'assistant', content: 'No workspaces.' });
      send({}, 'stop');
    }
    res.end('data: [DONE]\n\n');
  });

  async function testCopilot(t) {
    const dir = await mkdtemp(join(tmpdir(), 'sim-gui-copilot-test-'));
    t.after(() => rm(dir, { recursive: true, force: true }));
    const authPath = join(dir, 'credentials', 'auth.json');
    const env = {
      ...process.env, PI_OFFLINE: '1', PI_PROVIDER: 'github-copilot',
      PI_MODEL: 'gemini-3.8-flash', PI_AUTH_PATH: authPath,
      PI_CODING_AGENT_DIR: join(dir, 'credentials'), HOME: dir,
    };
    const args = ['--import', './test/copilot-mock.mjs'];
    const child = spawn(process.execPath, [...args, 'dist/server.js'], { env, stdio: ['ignore', 'pipe', 'pipe'] });
    t.after(() => child.kill('SIGTERM'));
    let stderr = '';
    child.stderr.on('data', (data) => { stderr += data; });
    await Promise.race([
      new Promise((resolve) => child.stdout.on('data', (data) => {
        if (data.toString().includes('Pi sidecar listening')) resolve();
      })),
      once(child, 'exit').then(() => { throw new Error(`sidecar exited: ${stderr}`); }),
    ]);
    async function connect() {
      const ws = new WebSocket('ws://127.0.0.1:8765');
      await once(ws, 'open');
      return ws;
    }
    const unauthenticated = await connect();
    unauthenticated.send(JSON.stringify({ type: 'init', tools: [] }));
    const [missing] = await once(unauthenticated, 'message');
    assert.match(JSON.parse(missing.toString()).message, /not signed in/);
    unauthenticated.close();

    const login = spawn(process.execPath, [...args, 'node_modules/.bin/pi', 'auth', 'login', 'github-copilot', '--no-browser'], {
      env: { ...env, PI_TEST_TTY: '1' }, stdio: ['pipe', 'pipe', 'pipe'],
    });
    t.after(() => login.kill('SIGTERM'));
    let output = '';
    let loginError = '';
    let answered = false;
    login.stdout.on('data', (data) => {
      output += data;
      if (!answered && output.includes('GitHub Enterprise')) {
        answered = true;
        login.stdin.write('\n');
      }
    });
    login.stderr.on('data', (data) => { loginError += data; });
    const [code] = await once(login, 'exit');
    assert.equal(code, 0, loginError);
    assert.match(output, /FAKE-CODE/);
    assert.match(output, /Logged in to GitHub Copilot/);
    assert.doesNotMatch(output, /fake-refresh|fake-access/);
    assert.equal((await stat(authPath)).mode & 0o777, 0o600);
    const list = spawnSync(process.execPath, [...args, 'node_modules/.bin/pi', '--list-models', 'github-copilot'], {
      env: { ...env, PI_TEST_TTY: '1' }, encoding: 'utf8', timeout: 15000,
    });
    assert.equal(list.status, 0, list.stderr);
    assert.match(list.stdout, /gemini-3\.8-flash/);
    const auth = JSON.parse(await readFile(authPath, 'utf8'));
    auth['github-copilot'].expires = 0;
    await writeFile(authPath, JSON.stringify(auth));

    const ws = await connect();
    t.after(() => ws.close());
    ws.send(JSON.stringify({
      type: 'init',
      tools: [{ name: 'sim_list_workspaces', description: 'List workspaces', inputSchema: { type: 'object', properties: {} } }],
    }));
    const [ready] = await once(ws, 'message');
    assert.equal(JSON.parse(ready.toString()).type, 'ready');
    ws.send(JSON.stringify({ type: 'prompt', text: 'A fictional question' }));
    const [toolCall] = await once(ws, 'message');
    const call = JSON.parse(toolCall.toString());
    assert.equal(call.type, 'tool_call');
    assert.equal(call.name, 'sim_list_workspaces');
    ws.send(JSON.stringify({ type: 'tool_result', id: call.id, text: 'No fictional workspaces.' }));
    const responses = [];
    while (!responses.some((message) => message.type === 'done' || message.type === 'error')) {
      const [data] = await once(ws, 'message');
      responses.push(JSON.parse(data.toString()));
    }
    assert.deepEqual(responses, [{ type: 'delta', text: 'Synthetic answer.' }, { type: 'done' }]);
    const updated = JSON.parse(await readFile(authPath, 'utf8'));
    assert.ok(updated['github-copilot'].expires > Date.now());

    ws.close();
    child.kill('SIGTERM');
    await once(child, 'exit');
    const restarted = spawn(process.execPath, [...args, 'dist/server.js'], { env, stdio: ['ignore', 'pipe', 'pipe'] });
    t.after(() => restarted.kill('SIGTERM'));
    let restartError = '';
    restarted.stderr.on('data', (data) => { restartError += data; });
    await Promise.race([
      new Promise((resolve) => restarted.stdout.on('data', (data) => {
        if (data.toString().includes('Pi sidecar listening')) resolve();
      })),
      once(restarted, 'exit').then(() => { throw new Error(`sidecar exited: ${restartError}`); }),
    ]);
    const afterRestart = await connect();
    afterRestart.send(JSON.stringify({ type: 'init', tools: [] }));
    const [persisted] = await once(afterRestart, 'message');
    assert.equal(JSON.parse(persisted.toString()).type, 'ready');
    afterRestart.close();

    const logout = spawn(process.execPath, [...args, 'node_modules/.bin/pi', 'auth', 'logout', 'github-copilot'], { env, stdio: ['ignore', 'pipe', 'pipe'] });
    let logoutError = '';
    logout.stderr.on('data', (data) => { logoutError += data; });
    const [logoutCode] = await once(logout, 'exit');
    assert.equal(logoutCode, 0, logoutError);
    const afterLogout = await connect();
    afterLogout.send(JSON.stringify({ type: 'init', tools: [] }));
    const [removed] = await once(afterLogout, 'message');
    assert.match(JSON.parse(removed.toString()).message, /not signed in/);
    afterLogout.close();
  }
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
  const socket = new WebSocket('ws://127.0.0.1:8765');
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
  assert.equal((await next()).type, 'done');
  socket.send(JSON.stringify({ type: 'prompt', text: 'Explain again' }));
  assert.deepEqual(await next(), { type: 'delta', text: 'No workspaces.' });
  assert.equal((await next()).type, 'done');
  socket.send(JSON.stringify({ type: 'prompt', text: 'One more question' }));
  const error = await next();
  assert.equal(error.type, 'error');
  assert.ok(error.message);
  child.kill('SIGTERM');
  await once(child, 'exit');
  await t.test('Copilot device login persists credentials and refreshes them for dashboard sessions', testCopilot);
});

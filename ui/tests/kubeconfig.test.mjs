import assert from 'node:assert/strict';
import { exec } from 'node:child_process';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { promisify } from 'node:util';
import test from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/utils/kubeconfig.ts', import.meta.url), 'utf8');
const compiled = ts.transpileModule(source, {
  compilerOptions: { module: ts.ModuleKind.ESNext },
}).outputText;
const { buildKubeconfigCurlCommand } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`);
const run = promisify(exec);

test('download commands stop before the next operation on HTTP errors', async (t) => {
  const server = createServer((request, response) => {
    response.writeHead(Number(request.url.slice(1)));
    response.end('example');
  });
  await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise((resolve, reject) => server.close((err) => err ? reject(err) : resolve())));
  const origin = `http://127.0.0.1:${server.address().port}`;

  for (const status of [401, 500]) {
    const command = `${buildKubeconfigCurlCommand(origin, `/${status}`, '/dev/null')} && printf follow-on`;
    await assert.rejects(run(command), (error) => {
      assert.equal(error.code, 22);
      assert.equal(error.stdout, '');
      return true;
    });
  }
  const command = `${buildKubeconfigCurlCommand(origin, '/200', '/dev/null')} && printf follow-on`;
  assert.equal((await run(command)).stdout, 'follow-on');
});

test('HTTPS commands retain their existing TLS option and report failures', () => {
  const command = buildKubeconfigCurlCommand('https://example.com', '/api', '/dev/null');
  assert.match(command, /--fail/);
  assert.match(command, /--show-error/);
  assert.match(command, / -k /);
});

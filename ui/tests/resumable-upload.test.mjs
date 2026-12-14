import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/features/workspaces/uploadMatching.ts', import.meta.url), 'utf8');
const compiled = ts.transpileModule(source, { compilerOptions: { module: ts.ModuleKind.ESNext } }).outputText;
const { findResumableUpload } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`);

test('resume requires matching content, size, and order while preserving other sessions', () => {
  const first = { name: 'example.parta', size: 5, sha256: 'first' };
  const second = { name: 'example.partb', size: 6, sha256: 'second' };
  const old = { id: 'old', state: 'uploading', files: [first, second] };
  const other = { id: 'other', state: 'uploading', files: [{ ...first, sha256: 'different' }] };
  const sessions = [old, other];

  assert.equal(findResumableUpload(sessions, [{ ...first, name: 'renamed.parta' }, second]), old);
  assert.equal(findResumableUpload(sessions, [second, first]), undefined);
  assert.equal(findResumableUpload(sessions, [first, { ...second, size: 7 }]), undefined);
  assert.equal(findResumableUpload(sessions, [{ ...first, sha256: 'different' }]), other);
  assert.equal(findResumableUpload(sessions, [first, second]), old);
});

test('matching processing sessions are reused, while failed sessions are not resumed automatically', () => {
  const files = [{ name: 'example.zip', size: 5, sha256: 'first' }];
  const processing = { id: 'processing', state: 'processing', files };
  assert.equal(findResumableUpload([{ ...processing, state: 'failed' }, processing], files), processing);
  assert.equal(findResumableUpload([{ ...processing, state: 'failed' }], files), undefined);
});

test('resume requires the complete file list and matching hashes for equal-sized files', () => {
  const first = { name: 'example.parta', size: 5, sha256: 'first' };
  const second = { name: 'example.partb', size: 5, sha256: 'second' };
  const session = { id: 'existing', state: 'uploading', files: [first, second] };

  assert.equal(findResumableUpload([session], [first]), undefined);
  assert.equal(findResumableUpload([session], [first, { ...second, sha256: 'different' }]), undefined);
});

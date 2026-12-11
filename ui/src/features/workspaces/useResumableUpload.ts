import { useCallback, useEffect, useRef, useState } from 'react';
import { isAxiosError } from 'axios';
import { sha256 } from '@noble/hashes/sha256';
import { bytesToHex } from '@noble/hashes/utils';
import {
  cancelUpload, completeUpload, createUpload, getUpload, listUploads, putUploadChunk,
} from '../../api';
import type { UploadFile, UploadSession } from '../../api';
import { findResumableUpload } from './uploadMatching';

const readSize = 4 * 1024 * 1024;
const pause = () => new Promise<void>((resolve) => setTimeout(resolve, 3000));

function retryable(error: unknown) {
  return isAxiosError(error) && (!error.response || [502, 503, 504].includes(error.response.status));
}

function errorText(error: unknown) {
  if (isAxiosError(error) && typeof error.response?.data === 'string') return error.response.data.trim();
  return error instanceof Error ? error.message : 'Unexpected upload error';
}

async function fileDigest(file: File, active: () => boolean) {
  const hash = sha256.create();
  for (let offset = 0; offset < file.size; offset += readSize) {
    if (!active()) throw new Error('Upload view closed');
    hash.update(new Uint8Array(await file.slice(offset, offset + readSize).arrayBuffer()));
  }
  return bytesToHex(hash.digest());
}

export function useResumableUpload(workspace: string, onComplete: () => void) {
  const [sessions, setSessions] = useState<UploadSession[]>([]);
  const [current, setCurrent] = useState<UploadSession | null>(null);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');
  const alive = useRef(true);

  useEffect(() => {
    alive.current = true;
    return () => { alive.current = false; };
  }, []);

  const retry = useCallback(async <T,>(operation: () => Promise<T>): Promise<T> => {
    for (;;) {
      if (!alive.current) throw new Error('Upload view closed');
      try {
        return await operation();
      } catch (err) {
        if (!retryable(err)) throw err;
        if (alive.current) setMessage('Connection interrupted. Waiting for the server to recover...');
        await pause();
      }
    }
  }, []);

  const refresh = useCallback(async () => {
    try {
      const found = await listUploads(workspace);
      if (alive.current) setSessions(found);
    } catch (err) {
      if (alive.current) setError(`Could not load previous uploads: ${errorText(err)}`);
    }
  }, [workspace]);

  useEffect(() => {
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    const load = () => {
      listUploads(workspace).then((found) => {
        if (active) { setSessions(found); setError(''); }
      }).catch((err) => {
        if (active) {
          setError(`Could not load previous uploads: ${errorText(err)}`);
          if (retryable(err)) timer = setTimeout(load, 3000);
        }
      });
    };
    load();
    return () => { active = false; clearTimeout(timer); };
  }, [workspace]);

  useEffect(() => {
    if (busy) return;
    const processing = sessions.filter((session) => session.state === 'processing');
    if (!processing.length) return;
    const timer = setInterval(() => {
      void Promise.all(processing.map((session) => getUpload(workspace, session.id))).then((updated) => {
        if (!alive.current) return;
        if (updated.some((session) => session.state === 'complete')) {
          onComplete();
          return;
        }
        setSessions((previous) => previous.map((session) =>
          updated.find((item) => item.id === session.id) ?? session));
      }).catch((err) => {
        if (alive.current) setError(`Could not check import status: ${errorText(err)}`);
      });
    }, 3000);
    return () => clearInterval(timer);
  }, [busy, onComplete, sessions, workspace]);

  const upload = useCallback(async (selected: File[]) => {
    if (!selected.length || busy) return;
    setBusy(true);
    setError('');
    setCurrent(null);
    try {
      setMessage('Verifying files...');
      const metadata: UploadFile[] = [];
      for (const file of selected) {
        metadata.push({ name: file.name, size: file.size, sha256: await fileDigest(file, () => alive.current) });
        if (!alive.current) return;
      }
      let existing = await retry(() => listUploads(workspace));
      let session = findResumableUpload(existing, metadata);
      if (!session) {
        for (;;) {
          try {
            session = await createUpload(workspace, metadata);
            break;
          } catch (err) {
            if (!retryable(err) && !(isAxiosError(err) && err.response?.status === 429)) throw err;
            setMessage('Connection interrupted. Waiting for the server to recover...');
            await pause();
            existing = await retry(() => listUploads(workspace));
            session = findResumableUpload(existing, metadata);
            if (session) break;
          }
        }
      }
      setCurrent(session);
      for (let file = 0; file < selected.length; file++) {
        for (let offset = 0, chunk = 0; offset < selected[file].size; offset += session.chunkSize, chunk++) {
          if (!alive.current) return;
          const key = `${file}-${chunk}`;
          if (session.chunks[key]) continue;
          const data = selected[file].slice(offset, offset + session.chunkSize);
          const digest = bytesToHex(sha256(new Uint8Array(await data.arrayBuffer())));
          for (;;) {
            setMessage('Uploading...');
            try {
              session = await putUploadChunk(workspace, session.id, file, chunk, data, digest);
              break;
            } catch (err) {
              if (!retryable(err) && !(isAxiosError(err) && err.response?.status === 429)) throw err;
              setMessage('Connection interrupted. Waiting for the server to recover...');
              await pause();
              session = await retry(() => getUpload(workspace, session!.id));
              if (session.chunks[key]) {
                if (session.chunks[key] !== digest) throw new Error('Saved chunk checksum does not match', { cause: err });
                break;
              }
            }
          }
          if (alive.current) setCurrent(session);
        }
      }
      setMessage('Processing...');
      session = await retry(() => completeUpload(workspace, session!.id));
      while (session.state === 'processing') {
        if (alive.current) setCurrent(session);
        await pause();
        session = await retry(() => getUpload(workspace, session!.id));
      }
      if (session.state !== 'complete') throw new Error(session.error || 'Import failed');
      if (alive.current) onComplete();
    } catch (err) {
      if (alive.current) {
        setError(`Import failed: ${errorText(err)}`);
        setCurrent(null);
        await refresh();
      }
    } finally {
      if (alive.current) { setBusy(false); setMessage(''); }
    }
  }, [busy, onComplete, refresh, retry, workspace]);

  const cancel = useCallback(async (id: string) => {
    try {
      await cancelUpload(workspace, id);
      await refresh();
    } catch (err) {
      setError(`Could not cancel upload: ${errorText(err)}`);
    }
  }, [refresh, workspace]);

  const retryImport = useCallback(async (id: string) => {
    setBusy(true);
    setError('');
    setMessage('Processing...');
    try {
      let session = await retry(() => completeUpload(workspace, id));
      while (session.state === 'processing') {
        if (alive.current) setCurrent(session);
        await pause();
        session = await retry(() => getUpload(workspace, id));
      }
      if (session.state !== 'complete') throw new Error(session.error || 'Import failed');
      if (alive.current) onComplete();
    } catch (err) {
      if (alive.current) {
        setError(`Import failed: ${errorText(err)}`);
        setCurrent(null);
        await refresh();
      }
    } finally {
      if (alive.current) { setBusy(false); setMessage(''); }
    }
  }, [onComplete, refresh, retry, workspace]);

  return { sessions, current, busy, message, error, upload, cancel, retryImport };
}

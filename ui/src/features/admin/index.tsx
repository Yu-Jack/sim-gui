import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import { Eye } from 'lucide-react';
import { httpClient } from '../../api/http';
import { formatBytes } from '../../utils/format';

interface AdminVersion {
  id: string;
  running: boolean | null;
  cpuMillicores?: number;
  memoryBytes?: number;
  storageBytes?: number;
}

interface AdminWorkspace {
  name: string;
  runningCount: number | null;
  storageBytes?: number;
  pendingUploadBytes?: number;
  otherStorageBytes?: number;
  versions: AdminVersion[];
}

interface AdminUser {
  user: string;
  login?: string;
  storageBytes?: number;
  otherStorageBytes?: number;
  workspaces: AdminWorkspace[];
  error?: boolean;
}

interface AdminStorage {
  usedBytes: number;
  capacityBytes: number;
}

interface AdminResponse {
  storage?: AdminStorage;
  users: AdminUser[];
}

const INTERVALS = [5, 10, 15] as const;
const INTERVAL_KEY = 'sim-gui:admin-poll-seconds';

function readInterval(): number {
  try {
    const stored = Number(localStorage.getItem(INTERVAL_KEY));
    return INTERVALS.some((value) => value === stored) ? stored : 10;
  } catch {
    return 10;
  }
}

function formatCPU(millicores?: number) {
  return millicores === undefined ? 'unknown' : `${millicores}m`;
}

function formatMemory(bytes?: number) {
  if (bytes === undefined) return 'unknown';
  const mib = bytes / (1024 * 1024);
  return mib >= 1024 ? `${(mib / 1024).toFixed(1)} GiB` : `${Math.round(mib)} MiB`;
}

function formatStorage(bytes?: number) {
  if (bytes === undefined) return 'unknown';
  return bytes === 0 ? '0 B' : formatBytes(bytes);
}

function branch(isLast: boolean) {
  return isLast ? '└── ' : '├── ';
}

function Row({ prefix, label, right, bold }: { prefix: string; label: React.ReactNode; right?: React.ReactNode; bold?: boolean }) {
  return (
    <div className="flex items-baseline justify-between gap-4 leading-7">
      <div className="min-w-0 whitespace-pre text-gray-400">
        {prefix}
        <span className={bold ? 'font-semibold text-gray-900' : 'text-gray-800'}>{label}</span>
      </div>
      {right && <div className="whitespace-nowrap">{right}</div>}
    </div>
  );
}

function VersionRow({ version, prefix }: { version: AdminVersion; prefix: string }) {
  let status: React.ReactNode;
  if (version.running === null) {
    status = <span className="text-amber-700">unknown</span>;
  } else if (version.running) {
    status = (
      <span className="inline-flex items-center gap-1.5 font-medium text-green-700">
        <span className="h-2 w-2 rounded-full bg-green-500" />
        running
      </span>
    );
  } else {
    status = <span className="text-gray-500">stopped</span>;
  }
  return (
    <Row
      prefix={prefix}
      label={version.id}
      right={
        <span className="flex items-baseline gap-5 text-sm">
          <span className="text-gray-600">Storage {formatStorage(version.storageBytes)}</span>
          {version.running && (
            <span className="text-gray-600">
              CPU {formatCPU(version.cpuMillicores)} · Mem {formatMemory(version.memoryBytes)}
            </span>
          )}
          {status}
        </span>
      }
    />
  );
}

export default function Admin() {
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [storage, setStorage] = useState<AdminStorage | undefined>();
  const [error, setError] = useState('');
  const [updatedAt, setUpdatedAt] = useState<Date | null>(null);
  const [seconds, setSeconds] = useState(readInterval);
  const loading = useRef(false);

  const load = useCallback(async () => {
    if (loading.current) return;
    loading.current = true;
    try {
      const response = await httpClient.get<AdminResponse>('/admin/workspaces');
      setUsers(response.data.users);
      setStorage(response.data.storage);
      setUpdatedAt(new Date());
      setError('');
    } catch (err) {
      console.error('Failed to load administration data', err);
      setError('Unable to refresh administration data. Administrator authorization is required.');
    } finally {
      loading.current = false;
    }
  }, []);

  useEffect(() => {
    const run = async () => { await load(); };
    void run();
    const timer = setInterval(() => {
      if (!document.hidden) void load();
    }, seconds * 1000);
    return () => clearInterval(timer);
  }, [load, seconds]);

  const changeInterval = (value: number) => {
    setSeconds(value);
    try {
      localStorage.setItem(INTERVAL_KEY, String(value));
    } catch {
      // Ignore storage errors (e.g. private browsing)
    }
  };

  return (
    <section className="w-full max-w-4xl mx-auto p-6 space-y-5">
      <header className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-2xl font-semibold text-gray-900">Administration</h1>
          <p className="text-sm text-gray-500">Support-bundle simulators by user and workspace</p>
        </div>
        <div className="flex items-center gap-3 text-sm">
          <label className="flex items-center gap-2 text-gray-600">
            Auto refresh
            <select
              value={seconds}
              onChange={(event) => changeInterval(Number(event.target.value))}
              className="rounded-md border border-gray-300 px-2 py-1.5"
            >
              {INTERVALS.map((value) => (
                <option key={value} value={value}>{value}s</option>
              ))}
            </select>
          </label>
          <button onClick={() => void load()} className="px-3 py-1.5 border rounded hover:bg-gray-100">Refresh</button>
        </div>
      </header>

      {error && (
        <p role="alert" className="text-red-700">
          {error}{users && updatedAt ? ` Showing data from ${updatedAt.toLocaleTimeString()}.` : ''}
        </p>
      )}
      {!users && !error && <p role="status">Loading...</p>}
      {users && (
        <section aria-label="Shared storage usage" className="rounded-md border border-gray-200 bg-white p-5 shadow-sm">
          <div className="flex flex-wrap items-end justify-between gap-4">
            <div>
              <p className="text-xs font-semibold uppercase tracking-wide text-gray-500">PVC filesystem · used / current capacity</p>
              {storage ? (
                <p className="mt-1 font-mono text-2xl font-semibold text-gray-900">
                  {formatStorage(storage.usedBytes)}
                  <span className="text-base font-normal text-gray-500"> / {formatStorage(storage.capacityBytes)}</span>
                </p>
              ) : (
                <p className="mt-1 text-sm text-gray-500">Storage metrics unavailable</p>
              )}
            </div>
            {storage && storage.capacityBytes > 0 && (
              <p className="font-mono text-sm text-gray-600">
                {((storage.usedBytes / storage.capacityBytes) * 100).toFixed(1)}% used
              </p>
            )}
          </div>
          {storage && storage.capacityBytes > 0 && (
            <div
              role="progressbar"
              aria-label="Shared storage capacity used"
              aria-valuemin={0}
              aria-valuemax={100}
              aria-valuenow={Math.min(100, (storage.usedBytes / storage.capacityBytes) * 100)}
              className="mt-3 h-2 overflow-hidden rounded-full bg-gray-100"
            >
              <div
                className="h-full rounded-full bg-sky-600 transition-[width]"
                style={{ width: `${Math.min(100, (storage.usedBytes / storage.capacityBytes) * 100)}%` }}
              />
            </div>
          )}
          <p className="mt-2 text-xs text-gray-500">
            Allocated file blocks. Workspace total = versions + pending uploads + other; user total = workspaces + other.
            Filesystem totals refresh at most every 10 seconds and can include shared files outside user totals.
          </p>
        </section>
      )}
      {users && (
        <div className="bg-white shadow rounded-md p-5 font-mono text-sm overflow-x-auto">
          {users.length === 0 && <p className="text-gray-500">No users found.</p>}
          {users.map((user) => (
            <div key={user.user} className="mb-4 last:mb-0">
              <Row
                prefix=""
                label={user.login ? (
                  <>
                    {user.login} <span className="font-normal text-gray-400">({user.user})</span>
                  </>
                ) : user.user}
                right={
                  <span className="text-sm font-normal text-gray-600">
                    Total {formatStorage(user.storageBytes)}
                    <span className="ml-4">Other {formatStorage(user.otherStorageBytes)}</span>
                  </span>
                }
                bold
              />
              {user.error && <Row prefix="└── " label={<span className="text-amber-700">workspace data unavailable</span>} />}
              {!user.error && user.workspaces.length === 0 && <Row prefix="└── " label={<span className="text-gray-500">no workspaces</span>} />}
              {!user.error && user.workspaces.map((workspace, wi) => {
                const lastWorkspace = wi === user.workspaces.length - 1;
                const count = workspace.runningCount;
                return (
                  <div key={workspace.name}>
                    <Row
                      prefix={branch(lastWorkspace)}
                      label={
                        <span className="inline-flex items-center gap-2">
                          <span>{workspace.name}</span>
                          <Link
                            to={`/admin/users/${encodeURIComponent(user.user)}/workspaces/${encodeURIComponent(workspace.name)}`}
                            aria-label={`View ${workspace.name} workspace for ${user.login || user.user} in read-only mode`}
                            className="inline-flex items-center gap-1 rounded border border-indigo-200 bg-indigo-50 px-2 py-0.5 font-sans text-xs font-medium text-indigo-700 hover:bg-indigo-100 focus:outline-none focus:ring-2 focus:ring-indigo-500"
                          >
                            <Eye className="h-3.5 w-3.5" />
                            View
                          </Link>
                        </span>
                      }
                      right={
                        <span className="text-sm text-gray-600">
                          {count === null ? 'running: unknown' : `${count} running`}
                          <span className="ml-4">Total {formatStorage(workspace.storageBytes)}</span>
                          <span className="ml-4">Pending {formatStorage(workspace.pendingUploadBytes)}</span>
                          <span className="ml-4">Other {formatStorage(workspace.otherStorageBytes)}</span>
                        </span>
                      }
                    />
                    {workspace.versions.map((version, vi) => (
                      <VersionRow
                        key={version.id}
                        version={version}
                        prefix={(lastWorkspace ? '    ' : '│   ') + branch(vi === workspace.versions.length - 1)}
                      />
                    ))}
                  </div>
                );
              })}
            </div>
          ))}
          {updatedAt && <p className="mt-4 text-xs text-gray-400">Updated {updatedAt.toLocaleTimeString()}</p>}
        </div>
      )}
    </section>
  );
}
